package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// LatestMessageStamp returns a stable stamp of the newest message row (or empty).
func (s *Store) LatestMessageStamp(ctx context.Context) (string, error) {
	var t *time.Time
	err := s.Pool.QueryRow(ctx, `SELECT max(created_at) FROM messages`).Scan(&t)
	if err != nil {
		return "", err
	}
	if t == nil {
		return "", nil
	}
	return t.UTC().Format(time.RFC3339Nano), nil
}

// ChatSummary is one WhatsApp conversation for the ops inbox.
type ChatSummary struct {
	UserID      string    `json:"user_id"`
	PhoneE164   string    `json:"phone"`
	DisplayName string    `json:"name"`
	Role        string    `json:"role"`
	IsGroup     bool      `json:"is_group"`
	LastDir     string    `json:"last_dir"`
	LastBody    string    `json:"last_body"`
	LastAt      time.Time `json:"last_at"`
	MsgCount    int64     `json:"msg_count"`
}

// ListChats returns conversations ordered by most recent message.
func (s *Store) ListChats(ctx context.Context, q string, limit int) ([]ChatSummary, error) {
	if limit <= 0 || limit > 200 {
		limit = 80
	}
	q = strings.TrimSpace(q)
	const sql = `
WITH latest AS (
  SELECT DISTINCT ON (m.user_id)
    m.user_id, m.direction, m.body, m.created_at
  FROM messages m
  ORDER BY m.user_id, m.created_at DESC
),
counts AS (
  SELECT user_id, COUNT(*)::bigint AS n FROM messages GROUP BY user_id
)
SELECT u.id::text, u.phone_e164, u.display_name, u.role,
       l.direction, l.body, l.created_at, COALESCE(c.n, 0)
FROM latest l
JOIN users u ON u.id = l.user_id
LEFT JOIN counts c ON c.user_id = u.id
WHERE ($1 = '' OR u.phone_e164 ILIKE '%'||$1||'%' OR u.display_name ILIKE '%'||$1||'%')
ORDER BY l.created_at DESC
LIMIT $2`
	rows, err := s.Pool.Query(ctx, sql, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ChatSummary
	for rows.Next() {
		var ch ChatSummary
		if err := rows.Scan(&ch.UserID, &ch.PhoneE164, &ch.DisplayName, &ch.Role,
			&ch.LastDir, &ch.LastBody, &ch.LastAt, &ch.MsgCount); err != nil {
			return nil, err
		}
		ch.IsGroup = IsGroupPhone(ch.PhoneE164)
		out = append(out, ch)
	}
	return out, rows.Err()
}

// MessagesAround lists messages for a user (oldest→newest within the window).
func (s *Store) MessagesAround(ctx context.Context, userID string, limit int, before *time.Time) ([]Message, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var (
		rows pgx.Rows
		err  error
	)
	if before != nil && !before.IsZero() {
		rows, err = s.Pool.Query(ctx, `
SELECT id::text, user_id::text, direction, COALESCE(provider_msg_id,''), body, created_at
FROM messages WHERE user_id=$1::uuid AND created_at < $2
ORDER BY created_at DESC LIMIT $3`, userID, *before, limit)
	} else {
		rows, err = s.Pool.Query(ctx, `
SELECT id::text, user_id::text, direction, COALESCE(provider_msg_id,''), body, created_at
FROM messages WHERE user_id=$1::uuid
ORDER BY created_at DESC LIMIT $2`, userID, limit)
	}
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// ResolveChatPhone normalizes DM phones; leaves g: group phones as-is.
func ResolveChatPhone(raw string) string {
	raw = strings.TrimSpace(raw)
	if IsGroupPhone(raw) {
		return raw
	}
	return NormalizePhoneE164(raw)
}

// MessagesByPhone resolves phone → user then loads messages.
func (s *Store) MessagesByPhone(ctx context.Context, phone string, limit int, before *time.Time) (User, []Message, error) {
	phone = ResolveChatPhone(phone)
	if phone == "" {
		return User{}, nil, fmt.Errorf("store: phone required")
	}
	u, err := s.GetUserByPhone(ctx, phone)
	if err != nil {
		return User{}, nil, err
	}
	msgs, err := s.MessagesAround(ctx, u.ID, limit, before)
	return u, msgs, err
}
