package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// GroupPhonePrefix marks synthetic user rows that represent a WhatsApp group.
const GroupPhonePrefix = "g:"

func GroupPhoneFromJID(jid string) string {
	d := digitsOnly(strings.TrimSuffix(strings.TrimSpace(jid), "@g.us"))
	if d == "" {
		return ""
	}
	return GroupPhonePrefix + d
}

func IsGroupPhone(phone string) bool {
	return strings.HasPrefix(strings.TrimSpace(phone), GroupPhonePrefix)
}

func (s *Store) UpsertLegacyGroup(ctx context.Context, jid, slug, displayName, prompt, memory, source string) error {
	jid = strings.TrimSpace(jid)
	slug = strings.TrimSpace(slug)
	if jid == "" || slug == "" {
		return fmt.Errorf("store: group jid and slug required")
	}
	if !strings.HasSuffix(jid, "@g.us") {
		if strings.Contains(jid, "@") {
			return fmt.Errorf("store: invalid group jid")
		}
		jid = jid + "@g.us"
	}
	if source == "" {
		source = "v1"
	}
	_, err := s.Pool.Exec(ctx, `
INSERT INTO legacy_groups (group_jid, slug, display_name, prompt_text, memory_text, source)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (group_jid) DO UPDATE SET
  slug = EXCLUDED.slug,
  display_name = CASE WHEN EXCLUDED.display_name <> '' THEN EXCLUDED.display_name ELSE legacy_groups.display_name END,
  prompt_text = CASE WHEN EXCLUDED.prompt_text <> '' THEN EXCLUDED.prompt_text ELSE legacy_groups.prompt_text END,
  memory_text = CASE WHEN EXCLUDED.memory_text <> '' THEN EXCLUDED.memory_text ELSE legacy_groups.memory_text END,
  imported_at = NOW()`,
		jid, slug, strings.TrimSpace(displayName), prompt, memory, source)
	return err
}

type LegacyGroup struct {
	JID         string
	Slug        string
	DisplayName string
	PromptText  string
	MemoryText  string
	NeedsAck    bool
}

func (s *Store) GetLegacyGroupByPhone(ctx context.Context, phone string) (LegacyGroup, error) {
	phone = strings.TrimSpace(phone)
	if !IsGroupPhone(phone) {
		return LegacyGroup{}, fmt.Errorf("store: not a group phone")
	}
	digits := strings.TrimPrefix(phone, GroupPhonePrefix)
	var g LegacyGroup
	var acked *string
	err := s.Pool.QueryRow(ctx, `
SELECT group_jid, slug, display_name, prompt_text, memory_text, fresh_start_ack_at::text
FROM legacy_groups
WHERE regexp_replace(group_jid, '[^0-9]', '', 'g') = $1
LIMIT 1`, digits).Scan(&g.JID, &g.Slug, &g.DisplayName, &g.PromptText, &g.MemoryText, &acked)
	if err == pgx.ErrNoRows {
		return LegacyGroup{}, fmt.Errorf("store: group not found")
	}
	if err != nil {
		return LegacyGroup{}, err
	}
	g.NeedsAck = acked == nil
	return g, nil
}

func (s *Store) MarkGroupFreshStartAck(ctx context.Context, phone string) error {
	if !IsGroupPhone(phone) {
		return nil
	}
	digits := strings.TrimPrefix(strings.TrimSpace(phone), GroupPhonePrefix)
	_, err := s.Pool.Exec(ctx, `
UPDATE legacy_groups SET fresh_start_ack_at = NOW()
WHERE regexp_replace(group_jid, '[^0-9]', '', 'g') = $1
  AND fresh_start_ack_at IS NULL`, digits)
	return err
}

func (s *Store) ListLegacyGroupJIDs(ctx context.Context) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT group_jid FROM legacy_groups ORDER BY slug`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var j string
		if err := rows.Scan(&j); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// UpsertGroupUser creates/updates the synthetic user row for a WhatsApp group.
func (s *Store) UpsertGroupUser(ctx context.Context, jid, slug, displayName string) (User, error) {
	phone := GroupPhoneFromJID(jid)
	if phone == "" || slug == "" {
		return User{}, fmt.Errorf("store: invalid group user")
	}
	ws := "g_" + slug
	if displayName == "" {
		displayName = slug
	}
	const q = `
INSERT INTO users (phone_e164, display_name, role, status, workspace_id, daily_token_budget)
VALUES ($1, $2, 'user', 'active', $3, -1)
ON CONFLICT (phone_e164) DO UPDATE SET
  display_name = CASE WHEN EXCLUDED.display_name = '' THEN users.display_name ELSE EXCLUDED.display_name END,
  workspace_id = EXCLUDED.workspace_id,
  daily_token_budget = -1,
  updated_at = NOW()
RETURNING id::text, phone_e164, display_name, role, status, workspace_id, daily_token_budget,
  COALESCE(free_messages_total,20), COALESCE(free_messages_used,0)`
	var u User
	err := s.Pool.QueryRow(ctx, q, phone, displayName, ws).Scan(
		&u.ID, &u.PhoneE164, &u.DisplayName, &u.Role, &u.Status, &u.WorkspaceID, &u.DailyBudget,
		&u.FreeMessagesTotal, &u.FreeMessagesUsed,
	)
	return u, err
}
