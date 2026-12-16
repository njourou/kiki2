package sandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
)

const (
	// ActiveWorkspaceFile is the legacy single-pointer path (single-worker only).
	// Prefer session files under SessionWorkspaceDir for parallel workers.
	ActiveWorkspaceFile = "/srv/kiki2/var/active_workspace"
	SessionWorkspaceDir = "/srv/kiki2/var/session-ws"
)

var (
	mu       sync.Mutex
	override string // test override for ActiveWorkspaceFile
	sessDir  string // test override for SessionWorkspaceDir
)

// SetActiveWorkspaceFileOverride is for unit tests only.
func SetActiveWorkspaceFileOverride(path string) {
	mu.Lock()
	defer mu.Unlock()
	override = path
}

// SetSessionWorkspaceDirOverride is for unit tests only.
func SetSessionWorkspaceDirOverride(dir string) {
	mu.Lock()
	defer mu.Unlock()
	sessDir = dir
}

func activeFile() string {
	mu.Lock()
	defer mu.Unlock()
	if override != "" {
		return override
	}
	if v := os.Getenv("KIKI2_ACTIVE_WORKSPACE_FILE"); v != "" {
		return v
	}
	return ActiveWorkspaceFile
}

func sessionDir() string {
	mu.Lock()
	defer mu.Unlock()
	if sessDir != "" {
		return sessDir
	}
	if v := os.Getenv("KIKI2_SESSION_WS_DIR"); v != "" {
		return v
	}
	return SessionWorkspaceDir
}

// SanitizeSessionID mirrors Hermes path-safe session components.
func SanitizeSessionID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(id))
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else if unicode.IsSpace(r) {
			b.WriteByte('_')
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

func sessionFile(sessionID string) string {
	safe := SanitizeSessionID(sessionID)
	if safe == "" {
		return ""
	}
	return filepath.Join(sessionDir(), safe)
}

// ActivateSession publishes workspace for one Hermes session (parallel-safe).
// Terminal wrapper resolves via HERMES_SESSION_ID → this file, and can also
// derive /srv/kiki2/workspaces/<id> from session id kiki2-<id>.
func ActivateSession(sessionID, workspacePath string) error {
	workspacePath = filepath.Clean(workspacePath)
	if workspacePath == "" || workspacePath == "." {
		return fmt.Errorf("sandbox: empty workspace path")
	}
	if _, err := os.Stat(workspacePath); err != nil {
		return fmt.Errorf("sandbox: workspace: %w", err)
	}
	f := sessionFile(sessionID)
	if f == "" {
		return fmt.Errorf("sandbox: empty session id")
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o750); err != nil {
		return err
	}
	tmp := f + ".tmp"
	if err := os.WriteFile(tmp, []byte(workspacePath+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, f)
}

// DeactivateSession leaves the mapping file in place on purpose: Hermes may
// still run terminal/init after the worker HTTP turn ends, and our session ids
// are stable per workspace (kiki2-<workspaceID>). Overwrite on next Activate.
func DeactivateSession(sessionID string) error {
	_ = sessionID
	return nil
}

// LookupSessionWorkspace returns the workspace path for a Hermes session id.
func LookupSessionWorkspace(sessionID string) (string, error) {
	f := sessionFile(sessionID)
	if f == "" {
		return "", fmt.Errorf("sandbox: empty session id")
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return "", err
	}
	ws := strings.TrimSpace(strings.ReplaceAll(string(b), "\r", ""))
	if ws == "" {
		return "", fmt.Errorf("sandbox: empty session workspace")
	}
	return ws, nil
}

// Activate publishes the current user's workspace (legacy shared file).
// Prefer ActivateSession for parallel workers.
func Activate(workspacePath string) error {
	workspacePath = filepath.Clean(workspacePath)
	if workspacePath == "" || workspacePath == "." {
		return fmt.Errorf("sandbox: empty workspace path")
	}
	if _, err := os.Stat(workspacePath); err != nil {
		return fmt.Errorf("sandbox: workspace: %w", err)
	}
	f := activeFile()
	if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
		return err
	}
	tmp := f + ".tmp"
	if err := os.WriteFile(tmp, []byte(workspacePath+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, f)
}

// Deactivate clears the legacy shared sandbox pointer.
func Deactivate() error {
	f := activeFile()
	err := os.Remove(f)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// BubblewrapCommand returns argv to run cmd inside bwrap bound to workspacePath at /workspace.
func BubblewrapCommand(workspacePath string, command []string) ([]string, error) {
	return BubblewrapCommandWithSkills(workspacePath, SkillsRootFromEnv(), command)
}

// SkillsRootFromEnv is the host path for the shared RO /skills mount.
func SkillsRootFromEnv() string {
	if v := strings.TrimSpace(os.Getenv("KIKI2_SKILLS_ROOT")); v != "" {
		return v
	}
	return "/srv/kiki2/skills"
}

// BubblewrapCommandWithSkills binds workspace at /workspace and skillsRoot RO at /skills.
func BubblewrapCommandWithSkills(workspacePath, skillsRoot string, command []string) ([]string, error) {
	workspacePath = filepath.Clean(workspacePath)
	if workspacePath == "" {
		return nil, fmt.Errorf("sandbox: empty workspace")
	}
	if len(command) == 0 {
		return nil, fmt.Errorf("sandbox: empty command")
	}
	bwrap, err := lookBwrap()
	if err != nil {
		return nil, err
	}
	args := []string{
		bwrap,
		"--die-with-parent",
		"--unshare-all",
		"--cap-drop", "ALL",
		"--proc", "/proc",
		"--dev", "/dev",
		"--tmpfs", "/tmp",
		"--ro-bind", "/usr", "/usr",
		"--ro-bind", "/lib", "/lib",
		"--ro-bind-try", "/lib64", "/lib64",
		"--ro-bind", "/bin", "/bin",
		"--ro-bind-try", "/sbin", "/sbin",
		"--ro-bind-try", "/etc/passwd", "/etc/passwd",
		"--ro-bind-try", "/etc/group", "/etc/group",
		"--bind", workspacePath, "/workspace",
	}
	skillsRoot = strings.TrimSpace(skillsRoot)
	if skillsRoot == "" {
		skillsRoot = SkillsRootFromEnv()
	}
	if st, err := os.Stat(skillsRoot); err == nil && st.IsDir() {
		args = append(args, "--ro-bind", skillsRoot, "/skills")
	} else {
		args = append(args, "--ro-bind-try", skillsRoot, "/skills")
	}
	args = append(args,
		"--chdir", "/workspace",
		"--setenv", "HOME", "/workspace",
		"--setenv", "KIKI2_INSIDE_BWRAP", "1",
		"--",
	)
	args = append(args, command...)
	return args, nil
}

func lookBwrap() (string, error) {
	for _, p := range []string{"/usr/bin/bwrap", "/bin/bwrap"} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", fmt.Errorf("sandbox: bwrap not found")
}

// IsSandboxPath reports whether p is under /workspace (sandbox view) or a host workspace root.
func IsSandboxPath(p string) bool {
	p = filepath.Clean(p)
	return p == "/workspace" || strings.HasPrefix(p, "/workspace"+string(filepath.Separator))
}
