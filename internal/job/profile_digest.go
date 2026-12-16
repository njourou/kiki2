package job

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/njourou/kiki2/internal/memory"
	"github.com/njourou/kiki2/internal/store"
)

// profileDigestBlock loads Postgres profile (migrating PROFILE.md once if empty)
// and returns the compact system-prompt section.
func (p *Pipeline) profileDigestBlock(ctx context.Context, user store.User, wsPath string, bundle memory.Bundle) string {
	prof, err := p.Store.GetProfile(ctx, user.ID)
	if err != nil {
		prof = store.UserProfile{UserID: user.ID}
	}
	if strings.TrimSpace(prof.Language) == "" && strings.TrimSpace(prof.Preferences) == "" {
		if migrated := importProfileMarkdown(wsPath); migrated != "" {
			_ = p.Store.UpsertProfile(ctx, user.ID, "", migrated)
			prof.Preferences = migrated
		}
	}
	var tasks []string
	for _, n := range bundle.WorkingNotes {
		if strings.TrimSpace(n.Content) != "" {
			tasks = append(tasks, n.Content)
		}
	}
	return store.ProfileDigest(user.DisplayName, prof, tasks)
}

func importProfileMarkdown(wsPath string) string {
	b, err := os.ReadFile(filepath.Join(wsPath, "PROFILE.md"))
	if err != nil || len(b) == 0 {
		return ""
	}
	var lines []string
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "- workspace_id") ||
			strings.HasPrefix(line, "- display_name") || strings.Contains(line, "Postgres") ||
			strings.Contains(line, "unused") {
			continue
		}
		line = strings.TrimPrefix(line, "- ")
		if line != "" {
			lines = append(lines, line)
		}
	}
	out := strings.Join(lines, "; ")
	if len(out) > 800 {
		out = out[:800]
	}
	return strings.TrimSpace(out)
}
