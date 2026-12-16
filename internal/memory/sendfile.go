package memory

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var sendWhatsAppExts = map[string]bool{
	".pdf": true, ".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true,
	".docx": true, ".xlsx": true, ".mp3": true, ".ogg": true, ".m4a": true, ".wav": true,
	".mp4": true, ".txt": true, ".csv": true,
}

func normalizeWorkspaceMediaPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	p = strings.TrimPrefix(p, "MEDIA:")
	p = strings.TrimSpace(p)
	p = strings.Trim(p, "`\"'")
	if !strings.HasPrefix(p, "/workspace/") {
		return "", fmt.Errorf("path must start with /workspace/")
	}
	if strings.Contains(p, "\x00") || strings.Contains(p, "..") {
		return "", fmt.Errorf("invalid path")
	}
	ext := strings.ToLower(filepath.Ext(p))
	if !sendWhatsAppExts[ext] {
		return "", fmt.Errorf("unsupported file type %s", ext)
	}
	return p, nil
}

func (e *Executor) verifyWorkspaceFile(wsPath string) error {
	root := strings.TrimSpace(e.WorkspaceRoot)
	if root == "" {
		root = strings.TrimSpace(os.Getenv("KIKI2_WORKSPACES_ROOT"))
	}
	if root == "" {
		root = "/srv/kiki2/workspaces"
	}
	wsID := strings.TrimSpace(e.WorkspaceID)
	if wsID == "" {
		return fmt.Errorf("workspace unavailable")
	}
	rel := filepath.Clean(filepath.FromSlash(strings.TrimPrefix(wsPath, "/workspace/")))
	if rel == "." || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("invalid path")
	}
	wsRoot := filepath.Clean(filepath.Join(root, wsID))
	full := filepath.Clean(filepath.Join(wsRoot, rel))
	sep := string(os.PathSeparator)
	if full != wsRoot && !strings.HasPrefix(full, wsRoot+sep) {
		return fmt.Errorf("path outside workspace")
	}
	st, err := os.Stat(full)
	if err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("file not found: %s", wsPath)
	}
	if st.Size() <= 0 {
		return fmt.Errorf("file empty")
	}
	if st.Size() > 16<<20 {
		return fmt.Errorf("file too large (max 16MB)")
	}
	return nil
}
