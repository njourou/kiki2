// Package relayflow confirms/cancels pending WhatsApp relays in the gateway.
// Drafting stays with the model (tools or MEMORY_OPS) so replies stay natural.
package relayflow

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/njourou/kiki2/internal/outbox"
	"github.com/njourou/kiki2/internal/store"
)

type Bus interface {
	Enqueue(ctx context.Context, msg outbox.Message) error
}

type Flow struct {
	Store  store.UsersAndMemory
	Outbox Bus
}

var (
	reConfirm = regexp.MustCompile(`(?i)^\s*(yes|y|yeah|yep|ok|okay|send(\s+it)?|go\s*ahead|confirm|do\s+it)\s*[.!]*\s*$`)
	reCancel  = regexp.MustCompile(`(?i)^\s*(no|n|nope|cancel|stop|never\s*mind|dont|don't)\s*[.!]*\s*$`)
	// Intent helpers for the worker when the model forgets to queue a draft.
	ReTextIntent = regexp.MustCompile(`(?i)^\s*(?:please\s+)?(?:can you\s+|could you\s+)?(?:text|send|message|msg|dm)\b(.+)$`)
	RePronoun    = regexp.MustCompile(`(?i)^(him|her|them|that|this|the\s+contact)\b`)
)

// Handle returns (handled, error). When handled, skip Hermes.
// Only YES/NO on an existing draft — the model drafts and replies.
func (f *Flow) Handle(ctx context.Context, user store.User, body string) (bool, error) {
	if f == nil || f.Store == nil || store.IsGroupPhone(user.PhoneE164) {
		return false, nil
	}
	text := strings.TrimSpace(body)
	if text == "" {
		return false, nil
	}

	pending, perr := f.Store.LatestPendingRelay(ctx, user.ID)
	hasPending := perr == nil && pending.PreviewToken != ""

	if hasPending && reConfirm.MatchString(text) {
		return true, f.confirm(ctx, user, pending)
	}
	if hasPending && reCancel.MatchString(text) {
		_ = f.Store.CancelPendingRelays(ctx, user.ID)
		return true, f.reply(ctx, user, "Okay, cancelled — nothing sent.")
	}
	return false, nil
}

// LooksLikeTextIntent reports whether the user is asking to text someone.
func LooksLikeTextIntent(body string) bool {
	return ReTextIntent.MatchString(strings.TrimSpace(body))
}

// EnsureDraftFromIntent queues a pass-along preview when the model replied but
// forgot tools/MEMORY_OPS. Returns the outbound draft text.
func EnsureDraftFromIntent(ctx context.Context, st store.UsersAndMemory, user store.User, body string) (string, error) {
	m := ReTextIntent.FindStringSubmatch(strings.TrimSpace(body))
	if m == nil || st == nil {
		return "", fmt.Errorf("not a text intent")
	}
	rest := strings.TrimSpace(m[1])
	rest = strings.TrimLeft(rest, " :,-")
	rest = regexp.MustCompile(`(?i)^(a|an)\s+`).ReplaceAllString(rest, "")
	contactQ, message := SplitContactMessage(rest)
	if message == "" {
		message = "Hey"
	}
	if strings.EqualFold(message, "hey") {
		message = "Hey 👋"
	}
	if contactQ == "" {
		contactQ = "them"
	}
	c, err := ResolveContact(ctx, st, user.ID, contactQ)
	if err != nil {
		return "", err
	}
	from := store.SenderDisplayLabel(user.DisplayName, user.PhoneE164)
	outbound := store.FormatRelayPassAlong(c.Label, from, message)
	_ = st.CancelPendingRelays(ctx, user.ID)
	if _, err := st.CreateRelayPreview(ctx, user.ID, user.PhoneE164, c.Phone, c.Label, outbound); err != nil {
		return "", err
	}
	return outbound, nil
}

// SplitContactMessage parses "pete hey" / "them a hey" style tails.
func SplitContactMessage(rest string) (contact, message string) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", ""
	}
	if RePronoun.MatchString(rest) {
		parts := strings.SplitN(rest, " ", 2)
		contact = parts[0]
		if len(parts) == 2 {
			message = strings.TrimSpace(parts[1])
			message = regexp.MustCompile(`(?i)^a\s+`).ReplaceAllString(message, "")
		}
		return contact, message
	}
	if fields := strings.Fields(rest); len(fields) > 0 {
		if ph := store.NormalizePhoneE164(fields[0]); ph != "" {
			contact = fields[0]
			if len(fields) > 1 {
				message = strings.Join(fields[1:], " ")
			}
			return contact, message
		}
	}
	if i := strings.IndexAny(rest, ":"); i > 0 {
		return strings.TrimSpace(rest[:i]), strings.TrimSpace(rest[i+1:])
	}
	fields := strings.Fields(rest)
	if len(fields) == 1 {
		return fields[0], "Hey"
	}
	return fields[0], strings.Join(fields[1:], " ")
}

// ResolveContact maps a label/pronoun to a saved contact.
func ResolveContact(ctx context.Context, st store.UsersAndMemory, userID, q string) (store.Contact, error) {
	q = strings.TrimSpace(q)
	if q == "" || RePronoun.MatchString(q) {
		return st.LatestContact(ctx, userID)
	}
	return st.FindContact(ctx, userID, q)
}

func (f *Flow) confirm(ctx context.Context, user store.User, pending store.RelaySlot) error {
	slot, err := f.Store.ConfirmRelaySend(ctx, user.ID, pending.PreviewToken, 6*time.Hour)
	if err != nil {
		return f.reply(ctx, user, "That draft expired — tell me again who to text and what to say.")
	}
	if f.Outbox == nil {
		return f.reply(ctx, user, "Send path is down right now — try again shortly.")
	}
	if err := f.Outbox.Enqueue(ctx, outbox.Message{
		UserID: user.ID,
		Phone:  slot.RecipientPhone,
		Body:   slot.OutboundBody,
	}); err != nil {
		return f.reply(ctx, user, "Couldn't send — try YES again in a moment.")
	}
	label := slot.ContactLabel
	if label == "" {
		label = slot.RecipientPhone
	}
	return f.reply(ctx, user, fmt.Sprintf("Sent to %s ✅ I'll ping you if they reply about this.", label))
}

func (f *Flow) reply(ctx context.Context, user store.User, body string) error {
	_ = f.Store.AppendMessage(ctx, user.ID, "out", "", body)
	if f.Outbox == nil {
		return nil
	}
	return f.Outbox.Enqueue(ctx, outbox.Message{UserID: user.ID, Phone: user.PhoneE164, Body: body})
}

var _ = time.Hour
