package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"github.com/njourou/kiki2/internal/sandbox"
)

func sandboxBubble(workspacePath string, command []string) ([]string, error) {
	return sandbox.BubblewrapCommand(workspacePath, command)
}

var safeID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

// Manager owns per-user sandbox directories under Root.
// All file operations for a user MUST go through Resolve so paths cannot escape.
type Manager struct {
	Root         string
	TemplateRoot string // optional; if empty, Ensure writes minimal stubs
}

type Info struct {
	UserID      string
	WorkspaceID string
	Path        string
}

func (m *Manager) ValidateID(id string) error {
	if !safeID.MatchString(id) {
		return fmt.Errorf("workspace: invalid id %q", id)
	}
	return nil
}

// Ensure creates the sandbox layout if missing.
func (m *Manager) Ensure(userID, displayName string) (Info, error) {
	if err := m.ValidateID(userID); err != nil {
		return Info{}, err
	}
	root, err := filepath.Abs(m.Root)
	if err != nil {
		return Info{}, fmt.Errorf("workspace: abs root: %w", err)
	}
	wsPath := filepath.Join(root, userID)
	for _, d := range []string{
		wsPath,
		filepath.Join(wsPath, "library"),
		filepath.Join(wsPath, "docs"),
		filepath.Join(wsPath, "tmp"),
		filepath.Join(wsPath, "inbox"),
		filepath.Join(wsPath, "skills"),
	} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return Info{}, fmt.Errorf("workspace: mkdir: %w", err)
		}
		_ = os.Chmod(d, 0o750)
	}

	vars := map[string]string{
		"WORKSPACE_ID":  userID,
		"DISPLAY_NAME":  displayName,
	}
	if err := m.seedFile(wsPath, "PROFILE.md", vars); err != nil {
		return Info{}, err
	}
	if err := m.seedFile(filepath.Join(wsPath, "library"), "INDEX.md", vars); err != nil {
		return Info{}, err
	}

	return Info{UserID: userID, WorkspaceID: userID, Path: wsPath}, nil
}

func (m *Manager) seedFile(dir, name string, vars map[string]string) error {
	dst := filepath.Join(dir, name)
	if _, err := os.Stat(dst); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}

	var body string
	if m.TemplateRoot != "" {
		src := filepath.Join(m.TemplateRoot, name)
		if name == "INDEX.md" {
			src = filepath.Join(m.TemplateRoot, "library", "INDEX.md")
		}
		b, err := os.ReadFile(src)
		if err == nil {
			body = string(b)
		}
	}
	if body == "" {
		body = defaultStub(name)
	}
	t, err := template.New(name).Parse(body)
	if err != nil {
		return fmt.Errorf("workspace: template %s: %w", name, err)
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o640)
	if err != nil {
		if os.IsExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()
	return t.Execute(f, vars)
}

func defaultStub(name string) string {
	switch name {
	case "PROFILE.md":
		return "# Workspace profile\n\n- workspace_id: {{.WORKSPACE_ID}}\n- display_name: {{.DISPLAY_NAME}}\n"
	case "INDEX.md":
		return "# Script library index\n\n| Project | Path | What it does | How to run |\n|---------|------|--------------|------------|\n| _(empty)_ | | | |\n"
	default:
		return ""
	}
}

// Resolve returns an absolute path under the user's sandbox.
// Rejects absolute inputs, .. traversal, and symlink escapes outside the sandbox.
func (m *Manager) Resolve(userID, rel string) (string, error) {
	if err := m.ValidateID(userID); err != nil {
		return "", err
	}
	raw := strings.TrimSpace(rel)
	if raw == "" {
		return "", fmt.Errorf("workspace: empty path")
	}
	if filepath.IsAbs(raw) || strings.HasPrefix(raw, "~") ||
		strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "\\") {
		return "", fmt.Errorf("workspace: absolute paths not allowed")
	}
	if hasDotDot(raw) {
		return "", fmt.Errorf("workspace: path escapes sandbox")
	}
	rel = filepath.Clean(raw)
	if rel == "." {
		rel = ""
	}
	if hasDotDot(rel) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("workspace: path escapes sandbox")
	}

	root, err := filepath.Abs(m.Root)
	if err != nil {
		return "", err
	}
	base := filepath.Join(root, userID)
	abs := filepath.Join(base, rel)

	// Evaluate symlinks on existing path prefixes.
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		// File may not exist yet — check parent chain stays under base.
		resolved = abs
	}
	baseResolved, err := filepath.EvalSymlinks(base)
	if err != nil {
		baseResolved = base
	}
	relCheck, err := filepath.Rel(baseResolved, resolved)
	if err != nil || strings.HasPrefix(relCheck, "..") {
		return "", fmt.Errorf("workspace: path escapes sandbox")
	}
	return abs, nil
}

func hasDotDot(p string) bool {
	for _, part := range strings.FieldsFunc(p, func(r rune) bool {
		return r == '/' || r == '\\'
	}) {
		if part == ".." {
			return true
		}
	}
	return false
}

// LibraryIndexPath is the canonical INDEX.md location.
func (m *Manager) LibraryIndexPath(userID string) (string, error) {
	return m.Resolve(userID, "library/INDEX.md")
}

// ReadLibraryIndex returns INDEX.md contents (empty string if missing).
func (m *Manager) ReadLibraryIndex(userID string) (string, error) {
	p, err := m.LibraryIndexPath(userID)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return string(b), nil
}

// BubblewrapArgs returns argv (including bwrap) to run command inside the
// user's sandbox. Prefer sandbox.Activate + Hermes terminal wrap for API mode;
// this helper is for direct exec and tests.
func (m *Manager) BubblewrapArgs(userID string, command ...string) ([]string, error) {
	info, err := m.Ensure(userID, userID)
	if err != nil {
		return nil, err
	}
	if len(command) == 0 {
		command = []string{"/bin/bash", "-c", "pwd"}
	}
	return sandboxBubble(info.Path, command)
}
