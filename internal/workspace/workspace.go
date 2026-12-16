package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"github.com/njourou/kiki2/internal/sandbox"
)

var safeID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

// Manager owns per-user sandbox directories under Root.
// All file operations for a user MUST go through Resolve so paths cannot escape.
type Manager struct {
	Root         string
	TemplateRoot string // optional; if empty, Ensure writes minimal stubs
	SkillsRoot   string // host path mounted RO at /skills (empty = default)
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

// SkillsHostPath returns the host directory of shared skills.
func (m *Manager) SkillsHostPath() string {
	if s := strings.TrimSpace(m.SkillsRoot); s != "" {
		return s
	}
	if v := strings.TrimSpace(os.Getenv("KIKI2_SKILLS_ROOT")); v != "" {
		return v
	}
	return "/srv/kiki2/skills"
}

// Ensure creates the sandbox layout and syncs managed seeds.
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
		filepath.Join(wsPath, "skills"), // personal extras only; shared skills live at /skills
		filepath.Join(wsPath, ".kiki2"),
	} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return Info{}, fmt.Errorf("workspace: mkdir: %w", err)
		}
		_ = os.Chmod(d, 0o750)
	}

	vars := map[string]string{
		"WORKSPACE_ID": userID,
		"DISPLAY_NAME": displayName,
	}
	// PROFILE.md is a one-shot stub only — live profile is Postgres.
	if err := m.seedCreateOnce(wsPath, "PROFILE.md", "PROFILE.md", vars); err != nil {
		return Info{}, err
	}
	// library/INDEX.md is user-owned after first write.
	if err := m.seedCreateOnce(filepath.Join(wsPath, "library"), "INDEX.md", "library/INDEX.md", vars); err != nil {
		return Info{}, err
	}
	// Managed templates (hash-synced). Add relative template paths here when needed.
	if err := m.syncManagedSeeds(wsPath, vars); err != nil {
		return Info{}, err
	}

	return Info{UserID: userID, WorkspaceID: userID, Path: wsPath}, nil
}

type seedHashes map[string]string

func seedHashFile(wsPath string) string {
	return filepath.Join(wsPath, ".kiki2", "seed-hashes.json")
}

func loadSeedHashes(wsPath string) seedHashes {
	b, err := os.ReadFile(seedHashFile(wsPath))
	if err != nil {
		return seedHashes{}
	}
	var h seedHashes
	if json.Unmarshal(b, &h) != nil || h == nil {
		return seedHashes{}
	}
	return h
}

func saveSeedHashes(wsPath string, h seedHashes) error {
	if err := os.MkdirAll(filepath.Join(wsPath, ".kiki2"), 0o750); err != nil {
		return err
	}
	b, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(seedHashFile(wsPath), b, 0o640)
}

// managedSeedSpecs lists template-relative paths that must stay in sync with templates.
// INDEX.md and PROFILE.md are intentionally absent (create-once / Postgres profile).
func managedSeedSpecs() []struct{ tpl, rel string } {
	return []struct{ tpl, rel string }{
		{tpl: "docs/WORKSPACE.md", rel: "docs/WORKSPACE.md"},
	}
}

func (m *Manager) syncManagedSeeds(wsPath string, vars map[string]string) error {
	specs := managedSeedSpecs()
	if len(specs) == 0 {
		return nil
	}
	hashes := loadSeedHashes(wsPath)
	changed := false
	for _, s := range specs {
		body, err := m.renderTemplate(s.tpl, filepath.Base(s.tpl), vars)
		if err != nil {
			return err
		}
		sum := sha256.Sum256([]byte(body))
		hexSum := hex.EncodeToString(sum[:])
		if hashes[s.rel] == hexSum {
			continue
		}
		dst := filepath.Join(wsPath, filepath.FromSlash(s.rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(dst, []byte(body), 0o640); err != nil {
			return err
		}
		hashes[s.rel] = hexSum
		changed = true
	}
	if changed {
		return saveSeedHashes(wsPath, hashes)
	}
	return nil
}

func (m *Manager) seedCreateOnce(dir, name, tplRel string, vars map[string]string) error {
	dst := filepath.Join(dir, name)
	if _, err := os.Stat(dst); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	body, err := m.renderTemplate(tplRel, name, vars)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o640)
	if err != nil {
		if os.IsExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()
	_, err = f.WriteString(body)
	return err
}

func (m *Manager) renderTemplate(tplRel, name string, vars map[string]string) (string, error) {
	var body string
	if m.TemplateRoot != "" {
		src := filepath.Join(m.TemplateRoot, filepath.FromSlash(tplRel))
		if b, err := os.ReadFile(src); err == nil {
			body = string(b)
		}
	}
	if body == "" {
		body = defaultStub(name)
	}
	t, err := template.New(name).Parse(body)
	if err != nil {
		return "", fmt.Errorf("workspace: template %s: %w", name, err)
	}
	var buf strings.Builder
	if err := t.Execute(&buf, vars); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func defaultStub(name string) string {
	switch name {
	case "PROFILE.md":
		return "# Workspace profile\n\nProfile lives in Postgres (injected each turn). This file is unused.\n\n- workspace_id: {{.WORKSPACE_ID}}\n- display_name: {{.DISPLAY_NAME}}\n"
	case "INDEX.md":
		return "# Script library index\n\n| Project | Path | What it does | How to run |\n|---------|------|--------------|------------|\n| _(empty)_ | | | |\n"
	default:
		return ""
	}
}

// Resolve returns an absolute path under the user's sandbox.
// Rejects absolute inputs, .. traversal, and symlink escapes outside the sandbox.
// For paths that do not exist yet, evaluates the deepest existing parent so a
// symlinked directory pointing outside the sandbox cannot be used as a write target.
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

	baseResolved, err := filepath.EvalSymlinks(base)
	if err != nil {
		baseResolved = base
	}

	checkUnderBase := func(resolved string) error {
		relCheck, err := filepath.Rel(baseResolved, resolved)
		if err != nil || strings.HasPrefix(relCheck, "..") || relCheck == ".." {
			return fmt.Errorf("workspace: path escapes sandbox")
		}
		return nil
	}

	// Walk upward to the deepest existing path, EvalSymlinks that, then join the remainder.
	probe := abs
	var missing []string
	for {
		resolved, err := filepath.EvalSymlinks(probe)
		if err == nil {
			if err := checkUnderBase(resolved); err != nil {
				return "", err
			}
			// Reconstruct target under the resolved parent.
			out := resolved
			for i := len(missing) - 1; i >= 0; i-- {
				out = filepath.Join(out, missing[i])
			}
			// Final containment: cleaned abs must still sit under baseResolved when joined via resolved parents.
			if err := checkUnderBase(filepath.Clean(out)); err != nil {
				// out may not exist; check parent chain only
				if len(missing) > 0 {
					if err2 := checkUnderBase(resolved); err2 != nil {
						return "", err2
					}
				} else {
					return "", err
				}
			}
			return abs, nil
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}
		missing = append(missing, filepath.Base(probe))
		probe = parent
	}
	// Nothing existed (even workspace root?) — fall back to joining under baseResolved check on abs's parent.
	if err := checkUnderBase(baseResolved); err != nil {
		return "", err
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
	return sandbox.BubblewrapCommandWithSkills(info.Path, m.SkillsHostPath(), command)
}
