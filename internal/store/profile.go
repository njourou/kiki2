package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// UserProfile is the durable per-user digest injected each turn.
type UserProfile struct {
	UserID      string
	Language    string
	Preferences string
}

func (s *Store) GetProfile(ctx context.Context, userID string) (UserProfile, error) {
	var p UserProfile
	err := s.Pool.QueryRow(ctx, `
SELECT user_id::text, COALESCE(language,''), COALESCE(preferences,'')
FROM user_profiles WHERE user_id=$1::uuid`, userID).Scan(&p.UserID, &p.Language, &p.Preferences)
	if err == pgx.ErrNoRows {
		return UserProfile{UserID: userID}, nil
	}
	return p, err
}

func (s *Store) UpsertProfile(ctx context.Context, userID, language, preferences string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return fmt.Errorf("store: user_id required")
	}
	_, err := s.Pool.Exec(ctx, `
INSERT INTO user_profiles (user_id, language, preferences, updated_at)
VALUES ($1::uuid, $2, $3, NOW())
ON CONFLICT (user_id) DO UPDATE SET
  language = CASE WHEN EXCLUDED.language = '' THEN user_profiles.language ELSE EXCLUDED.language END,
  preferences = CASE WHEN EXCLUDED.preferences = '' THEN user_profiles.preferences ELSE EXCLUDED.preferences END,
  updated_at = NOW()`,
		userID, strings.TrimSpace(language), strings.TrimSpace(preferences))
	return err
}

// ProfileDigest formats a compact block for the system prompt.
func ProfileDigest(displayName string, p UserProfile, openTasks []string) string {
	var b strings.Builder
	b.WriteString("## Profile\n")
	name := strings.TrimSpace(displayName)
	if name == "" {
		name = "(unknown)"
	}
	b.WriteString("- name: " + name + "\n")
	if lang := strings.TrimSpace(p.Language); lang != "" {
		b.WriteString("- language: " + lang + "\n")
	}
	if pref := strings.TrimSpace(p.Preferences); pref != "" {
		if len(pref) > 800 {
			pref = pref[:800] + "…"
		}
		b.WriteString("- preferences: " + pref + "\n")
	}
	if len(openTasks) > 0 {
		b.WriteString("- open_tasks:\n")
		n := 0
		for _, t := range openTasks {
			t = strings.TrimSpace(t)
			if t == "" {
				continue
			}
			if len(t) > 160 {
				t = t[:160] + "…"
			}
			b.WriteString("  - " + t + "\n")
			n++
			if n >= 8 {
				break
			}
		}
	}
	return b.String()
}
