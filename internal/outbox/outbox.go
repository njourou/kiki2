package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Message is a reply the gateway must deliver to a phone number.
type Message struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Phone     string    `json:"phone"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	// Line is the WhatsApp line (Kiki number) this reply must go out on: "main" or "wa2".
	// Empty means "main" (messages written before multi-line support).
	Line string `json:"line,omitempty"`
}

// Bus is the shared worker → gateway reply channel.
type Bus interface {
	Enqueue(ctx context.Context, msg Message) error
	// BlockingClaim waits for the next outbound message.
	BlockingClaim(ctx context.Context, timeout time.Duration) (Message, error)
	// RecordSent stores a short delivery log for e2e / debugging (no secrets).
	RecordSent(ctx context.Context, msg Message) error
	RecentSent(ctx context.Context, limit int64) ([]Message, error)
}

type RedisBus struct {
	RDB    *redis.Client
	Prefix string
}

func NewRedisBus(rdb *redis.Client, prefix string) *RedisBus {
	if prefix == "" {
		prefix = "kiki2:"
	}
	return &RedisBus{RDB: rdb, Prefix: prefix}
}

func (b *RedisBus) readyKey() string { return b.Prefix + "outbox" }
func (b *RedisBus) sentKey() string  { return b.Prefix + "sent" }

func (b *RedisBus) Enqueue(ctx context.Context, msg Message) error {
	if msg.Phone == "" || msg.Body == "" {
		return fmt.Errorf("outbox: phone and body required")
	}
	if msg.ID == "" {
		msg.ID = fmt.Sprintf("%d", time.Now().UnixNano())
	}
	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = time.Now().UTC()
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	return b.RDB.RPush(ctx, b.readyKey(), raw).Err()
}

func (b *RedisBus) BlockingClaim(ctx context.Context, timeout time.Duration) (Message, error) {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	res, err := b.RDB.BLPop(ctx, timeout, b.readyKey()).Result()
	if err == redis.Nil {
		return Message{}, err
	}
	if err != nil {
		return Message{}, err
	}
	if len(res) < 2 {
		return Message{}, fmt.Errorf("outbox: empty blpop")
	}
	var msg Message
	if err := json.Unmarshal([]byte(res[1]), &msg); err != nil {
		return Message{}, err
	}
	return msg, nil
}

func (b *RedisBus) RecordSent(ctx context.Context, msg Message) error {
	raw, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	pipe := b.RDB.Pipeline()
	pipe.LPush(ctx, b.sentKey(), raw)
	pipe.LTrim(ctx, b.sentKey(), 0, 199)
	_, err = pipe.Exec(ctx)
	return err
}

func (b *RedisBus) RecentSent(ctx context.Context, limit int64) ([]Message, error) {
	if limit <= 0 {
		limit = 20
	}
	raw, err := b.RDB.LRange(ctx, b.sentKey(), 0, limit-1).Result()
	if err != nil {
		return nil, err
	}
	out := make([]Message, 0, len(raw))
	for _, s := range raw {
		var m Message
		if json.Unmarshal([]byte(s), &m) == nil {
			out = append(out, m)
		}
	}
	return out, nil
}

// Sender adapts Bus to job.OutboundSender.
type Sender struct {
	Bus Bus
}

func (s Sender) Send(ctx context.Context, phone, body string) error {
	return s.Bus.Enqueue(ctx, Message{
		Phone: phone,
		Body:  body,
	})
}
