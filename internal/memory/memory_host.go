//go:build host

package memory

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/njourou/kiki2/internal/store"
)

// Bundle is the three-tier context injected into a turn.
// Summaries are never the source of truth — open tasks stay in WorkingNotes.
type Bundle struct {
	RecentTurns  []store.Message
	WorkingNotes []store.WorkingNote
	Reminders    []store.Reminder
	LongTerm     []string
}

type Retriever struct {
	Store    store.UsersAndMemory
	Embedder Embedder
}

func (r *Retriever) ForTurn(ctx context.Context, userID string, queryHint string) (Bundle, error) {
	recent, err := r.Store.RecentMessages(ctx, userID, 20)
	if err != nil {
		return Bundle{}, err
	}
	notes, err := r.Store.OpenWorkingNotes(ctx, userID)
	if err != nil {
		return Bundle{}, err
	}
	var longTerm []string
	hint := strings.TrimSpace(queryHint)
	if hint == "" && len(recent) > 0 {
		hint = recent[len(recent)-1].Body
	}
	var emb []float32
	if r.Embedder != nil && hint != "" {
		if v, err := r.Embedder.Embed(ctx, hint); err == nil {
			emb = v
		}
	}
	hits, err := r.Store.SearchMemories(ctx, userID, hint, emb, 12)
	if err == nil {
		for _, h := range hits {
			longTerm = append(longTerm, fmt.Sprintf("[%s] %s", h.Kind, h.Content))
		}
	}
	rems, _ := r.Store.ListPendingReminders(ctx, userID, 15)
	return Bundle{RecentTurns: recent, WorkingNotes: notes, Reminders: rems, LongTerm: longTerm}, nil
}

// SystemBlock renders a compact memory section for the system prompt.
func (b Bundle) SystemBlock() string {
	var sb strings.Builder
	sb.WriteString("## Working notes (source of truth for open tasks — never discard)\n")
	if len(b.WorkingNotes) == 0 {
		sb.WriteString("- (none)\n")
	} else {
		for _, n := range b.WorkingNotes {
			sb.WriteString(fmt.Sprintf("- [%s] %s\n", n.Kind, n.Content))
		}
	}
	sb.WriteString("\n## Pending WhatsApp reminders (source of truth — call list_reminders to also see recently fired)\n")
	if len(b.Reminders) == 0 {
		sb.WriteString("- (none) — if they ask to be reminded, call schedule_reminder\n")
	} else {
		loc, _ := time.LoadLocation("Africa/Nairobi")
		if loc == nil {
			loc = time.FixedZone("EAT", 3*3600)
		}
		for _, r := range b.Reminders {
			recur := ""
			if r.Recurrence != "" {
				recur = " [" + r.Recurrence + "]"
			}
			last := ""
			if r.FiredAt != nil {
				last = " last_fired=" + r.FiredAt.In(loc).Format("Mon 2 Jan 15:04 MST")
			}
			sb.WriteString(fmt.Sprintf("- id=%s next=%s%s%s — %s\n", r.ID, r.FireAt.In(loc).Format("Mon 2 Jan 15:04 MST"), recur, last, r.Body))
		}
	}
	if len(b.LongTerm) > 0 {
		sb.WriteString("\n## Relevant long-term memory\n")
		for _, f := range b.LongTerm {
			sb.WriteString("- ")
			sb.WriteString(f)
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}
