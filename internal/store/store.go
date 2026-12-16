package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type User struct {
	ID                string
	PhoneE164         string
	DisplayName       string
	Role              string
	Status            string
	WorkspaceID       string
	DailyBudget       int // <0 unlimited (groups/owner); 0 = message quota
	FreeMessagesTotal int
	FreeMessagesUsed  int
}

type Message struct {
	ID            string
	UserID        string
	Direction     string
	ProviderMsgID string
	Body          string
	CreatedAt     time.Time
}

type WorkingNote struct {
	ID      string
	UserID  string
	Kind    string
	Content string
	Status  string
}

type Store struct {
	Pool *pgxpool.Pool
}

func (s *Store) UpsertUserByPhone(ctx context.Context, phone, displayName, role string) (User, error) {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return User{}, fmt.Errorf("store: phone required")
	}
	if role == "" {
		role = "user"
	}
	ws := workspaceIDFromPhone(phone)
	budget := 0
	if role == "owner" {
		budget = -1 // owner is never message-quota gated
	}
	const q = `
INSERT INTO users (phone_e164, display_name, role, status, workspace_id, daily_token_budget)
VALUES ($1, $2, $3, 'active', $4, $5)
ON CONFLICT (phone_e164) DO UPDATE
SET display_name = CASE WHEN EXCLUDED.display_name = '' THEN users.display_name ELSE EXCLUDED.display_name END,
    role = CASE WHEN EXCLUDED.role = 'owner' THEN 'owner' ELSE users.role END,
    daily_token_budget = CASE WHEN EXCLUDED.role = 'owner' THEN -1 ELSE users.daily_token_budget END,
    updated_at = NOW()
RETURNING id::text, phone_e164, display_name, role, status, workspace_id, daily_token_budget,
  COALESCE(free_messages_total,20), COALESCE(free_messages_used,0)`
	var u User
	err := s.Pool.QueryRow(ctx, q, phone, displayName, role, ws, budget).Scan(
		&u.ID, &u.PhoneE164, &u.DisplayName, &u.Role, &u.Status, &u.WorkspaceID, &u.DailyBudget,
		&u.FreeMessagesTotal, &u.FreeMessagesUsed,
	)
	return u, err
}

func (s *Store) GetUserByPhone(ctx context.Context, phone string) (User, error) {
	var u User
	err := s.Pool.QueryRow(ctx, `
SELECT id::text, phone_e164, display_name, role, status, workspace_id, daily_token_budget,
  COALESCE(free_messages_total,20), COALESCE(free_messages_used,0)
FROM users WHERE phone_e164=$1`, phone).Scan(
		&u.ID, &u.PhoneE164, &u.DisplayName, &u.Role, &u.Status, &u.WorkspaceID, &u.DailyBudget,
		&u.FreeMessagesTotal, &u.FreeMessagesUsed,
	)
	if err == pgx.ErrNoRows {
		return User{}, fmt.Errorf("store: user not found")
	}
	return u, err
}

func (s *Store) GetUserByID(ctx context.Context, id string) (User, error) {
	var u User
	err := s.Pool.QueryRow(ctx, `
SELECT id::text, phone_e164, display_name, role, status, workspace_id, daily_token_budget,
  COALESCE(free_messages_total,20), COALESCE(free_messages_used,0)
FROM users WHERE id=$1::uuid`, id).Scan(
		&u.ID, &u.PhoneE164, &u.DisplayName, &u.Role, &u.Status, &u.WorkspaceID, &u.DailyBudget,
		&u.FreeMessagesTotal, &u.FreeMessagesUsed,
	)
	if err == pgx.ErrNoRows {
		return User{}, fmt.Errorf("store: user not found")
	}
	return u, err
}

func (s *Store) AppendMessage(ctx context.Context, userID, direction, providerMsgID, body string) error {
	_, err := s.Pool.Exec(ctx, `
INSERT INTO messages (user_id, direction, provider_msg_id, body)
VALUES ($1::uuid, $2, NULLIF($3,''), $4)
ON CONFLICT (user_id, provider_msg_id) DO NOTHING`,
		userID, direction, providerMsgID, body)
	return err
}

func (s *Store) RecentMessages(ctx context.Context, userID string, limit int) ([]Message, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.Pool.Query(ctx, `
SELECT id::text, user_id::text, direction, COALESCE(provider_msg_id,''), body, created_at
FROM messages WHERE user_id=$1::uuid
ORDER BY created_at DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.UserID, &m.Direction, &m.ProviderMsgID, &m.Body, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	// chronological for prompts
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

func (s *Store) OpenWorkingNotes(ctx context.Context, userID string) ([]WorkingNote, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT id::text, user_id::text, kind, content, status
FROM working_notes
WHERE user_id=$1::uuid AND status='open'
ORDER BY sort_order, created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WorkingNote
	for rows.Next() {
		var n WorkingNote
		if err := rows.Scan(&n.ID, &n.UserID, &n.Kind, &n.Content, &n.Status); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) UpsertWorkingNote(ctx context.Context, userID, kind, content string) error {
	if kind == "" {
		kind = "open_task"
	}
	_, err := s.Pool.Exec(ctx, `
INSERT INTO working_notes (user_id, kind, content, status)
VALUES ($1::uuid, $2, $3, 'open')`, userID, kind, content)
	return err
}

func (s *Store) AddUsage(ctx context.Context, userID string, prompt, completion, loops, inN, outN int) error {
	_, err := s.Pool.Exec(ctx, `
INSERT INTO usage_daily (user_id, day, prompt_tokens, completion_tokens, tool_loops, messages_in, messages_out)
VALUES ($1::uuid, (CURRENT_TIMESTAMP AT TIME ZONE 'Africa/Nairobi')::date, $2, $3, $4, $5, $6)
ON CONFLICT (user_id, day) DO UPDATE SET
  prompt_tokens = usage_daily.prompt_tokens + EXCLUDED.prompt_tokens,
  completion_tokens = usage_daily.completion_tokens + EXCLUDED.completion_tokens,
  tool_loops = usage_daily.tool_loops + EXCLUDED.tool_loops,
  messages_in = usage_daily.messages_in + EXCLUDED.messages_in,
  messages_out = usage_daily.messages_out + EXCLUDED.messages_out`,
		userID, prompt, completion, loops, inN, outN)
	return err
}

func (s *Store) SetDailyBudget(ctx context.Context, userID string, budget int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE users SET daily_token_budget=$2, updated_at=NOW() WHERE id=$1::uuid`, userID, budget)
	return err
}

func workspaceIDFromPhone(phone string) string {
	var b strings.Builder
	b.WriteString("u_")
	for _, r := range phone {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			b.WriteRune(r)
		}
	}
	id := b.String()
	if len(id) > 64 {
		id = id[:64]
	}
	return id
}
