package store

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type Memory struct {
	ID        string
	UserID    string
	Kind      string
	Content   string
	CreatedAt time.Time
}

type UsageDay struct {
	PromptTokens     int64
	CompletionTokens int64
	ToolLoops        int
	MessagesIn       int
	MessagesOut      int
}

func (s *Store) CompleteWorkingNote(ctx context.Context, userID, noteID string) error {
	_, err := s.Pool.Exec(ctx, `
UPDATE working_notes SET status='done', updated_at=NOW()
WHERE user_id=$1::uuid AND id=$2::uuid AND status='open'`, userID, noteID)
	return err
}

func (s *Store) CompleteWorkingNoteByContent(ctx context.Context, userID, contentSubstr string) error {
	_, err := s.Pool.Exec(ctx, `
UPDATE working_notes SET status='done', updated_at=NOW()
WHERE user_id=$1::uuid AND status='open' AND content ILIKE '%' || $2 || '%'`, userID, contentSubstr)
	return err
}

func (s *Store) AddMemory(ctx context.Context, userID, kind, content string, embedding []float32) error {
	if kind == "" {
		kind = "fact"
	}
	if embedding == nil {
		_, err := s.Pool.Exec(ctx, `
INSERT INTO memories (user_id, kind, content, source)
VALUES ($1::uuid, $2, $3, 'conversation')`, userID, kind, content)
		return err
	}
	_, err := s.Pool.Exec(ctx, `
INSERT INTO memories (user_id, kind, content, embedding, source)
VALUES ($1::uuid, $2, $3, $4::vector, 'conversation')`, userID, kind, content, vectorLiteral(embedding))
	return err
}

func (s *Store) SearchMemories(ctx context.Context, userID, query string, embedding []float32, limit int) ([]Memory, error) {
	if limit <= 0 {
		limit = 8
	}
	if embedding != nil {
		rows, err := s.Pool.Query(ctx, `
SELECT id::text, user_id::text, kind, content, created_at
FROM memories
WHERE user_id=$1::uuid AND embedding IS NOT NULL
ORDER BY embedding <=> $2::vector
LIMIT $3`, userID, vectorLiteral(embedding), limit)
		if err == nil {
			defer rows.Close()
			return scanMemories(rows)
		}
		// fall through to text search if vector query fails
	}
	rows, err := s.Pool.Query(ctx, `
SELECT id::text, user_id::text, kind, content, created_at
FROM memories
WHERE user_id=$1::uuid AND ($2 = '' OR content ILIKE '%' || $2 || '%')
ORDER BY updated_at DESC
LIMIT $3`, userID, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMemories(rows)
}

type memRows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}

func scanMemories(rows memRows) ([]Memory, error) {
	var out []Memory
	for rows.Next() {
		var m Memory
		if err := rows.Scan(&m.ID, &m.UserID, &m.Kind, &m.Content, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) UsageToday(ctx context.Context, userID string) (UsageDay, error) {
	var u UsageDay
	err := s.Pool.QueryRow(ctx, `
SELECT prompt_tokens, completion_tokens, tool_loops, messages_in, messages_out
FROM usage_daily WHERE user_id=$1::uuid AND day = (CURRENT_TIMESTAMP AT TIME ZONE 'Africa/Nairobi')::date`,
		userID).Scan(&u.PromptTokens, &u.CompletionTokens, &u.ToolLoops, &u.MessagesIn, &u.MessagesOut)
	if err != nil {
		// no row yet
		return UsageDay{}, nil
	}
	return u, nil
}

func (s *Store) ListDoneNotesOlderThan(ctx context.Context, olderThan time.Duration, limit int) ([]WorkingNote, error) {
	if limit <= 0 {
		limit = 100
	}
	secs := int(olderThan.Seconds())
	if secs < 1 {
		secs = 1
	}
	rows, err := s.Pool.Query(ctx, `
SELECT id::text, user_id::text, kind, content, status
FROM working_notes
WHERE status='done' AND updated_at < NOW() - make_interval(secs => $1)
ORDER BY updated_at ASC
LIMIT $2`, secs, limit)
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

func vectorLiteral(v []float32) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, x := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(fmt.Sprintf("%g", x))
	}
	b.WriteByte(']')
	return b.String()
}
