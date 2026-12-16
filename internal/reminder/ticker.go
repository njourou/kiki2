package reminder

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/njourou/kiki2/internal/outbox"
	"github.com/njourou/kiki2/internal/store"
)

type DueClaimer interface {
	ClaimDueReminders(ctx context.Context, limit int) ([]store.Reminder, error)
	AppendMessage(ctx context.Context, userID, direction, providerMsgID, body string) error
}

type Enqueuer interface {
	Enqueue(ctx context.Context, msg outbox.Message) error
}

// LineResolver returns the WhatsApp line a user's proactive messages should go out on.
type LineResolver interface {
	Get(ctx context.Context, userID string) string
}

// Loop polls due reminders and sends them on WhatsApp via the outbox.
func Loop(ctx context.Context, st DueClaimer, bus Enqueuer, every time.Duration) {
	LoopWithLines(ctx, st, bus, nil, every)
}

// LoopWithLines is Loop with per-user line routing (last line the user wrote to, else main).
func LoopWithLines(ctx context.Context, st DueClaimer, bus Enqueuer, lines LineResolver, every time.Duration) {
	if every <= 0 {
		every = 20 * time.Second
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := fireOnce(ctx, st, bus, lines); err != nil {
				log.Printf("reminders: %v", err)
			}
		}
	}
}

func fireOnce(ctx context.Context, st DueClaimer, bus Enqueuer, lines LineResolver) error {
	due, err := st.ClaimDueReminders(ctx, 40)
	if err != nil {
		return err
	}
	for _, r := range due {
		body := fmt.Sprintf("⏰ Reminder: %s", r.Body)
		ln := ""
		if lines != nil {
			ln = lines.Get(ctx, r.UserID)
		}
		if err := bus.Enqueue(ctx, outbox.Message{
			Line:   ln,
			UserID: r.UserID,
			Phone:  r.PhoneE164,
			Body:   body,
		}); err != nil {
			log.Printf("reminders: enqueue %s: %v", r.ID, err)
			continue
		}
		// Unique per fire so weekly/daily rows can append again.
		msgID := fmt.Sprintf("reminder:%s:%d", r.ID, time.Now().UnixNano())
		_ = st.AppendMessage(ctx, r.UserID, "out", msgID, body)
	}
	return nil
}
