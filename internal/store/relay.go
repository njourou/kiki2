package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type RelaySlot struct {
	ID             string
	SenderUserID   string
	SenderPhone    string
	RecipientPhone string
	ContactLabel   string
	OutboundBody   string
	Status         string
	PreviewToken   string
	ReplyBody      string
	ExpiresAt      *time.Time
}

func newPreviewToken() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// FormatRelayPassAlong builds the recipient-facing text for a relayed WhatsApp message.
// Example: "Hey Pete — Shem asked me to pass this on:\nHey 👋"
func FormatRelayPassAlong(recipientLabel, fromName, message string) string {
	who := strings.TrimSpace(recipientLabel)
	if who == "" || strings.HasPrefix(strings.ToLower(who), "contact ") {
		who = "there"
	}
	from := strings.TrimSpace(fromName)
	if from == "" {
		from = "someone"
	}
	msg := strings.TrimSpace(message)
	return fmt.Sprintf("Hey %s — %s asked me to pass this on:\n%s", who, from, msg)
}

// SenderDisplayLabel prefers a saved display name, else a short Kenya-local phone form.
func SenderDisplayLabel(displayName, phoneE164 string) string {
	if n := strings.TrimSpace(displayName); n != "" {
		return n
	}
	ph := NormalizePhoneE164(phoneE164)
	if strings.HasPrefix(ph, "+254") && len(ph) >= 13 {
		return "0" + ph[4:]
	}
	if ph != "" {
		return ph
	}
	return "someone"
}

// CreateRelayPreview stores a pending_confirm slot; does not send yet.
func (s *Store) CreateRelayPreview(ctx context.Context, senderUserID, senderPhone, recipientPhone, label, body string) (RelaySlot, error) {
	recipientPhone = NormalizePhoneE164(recipientPhone)
	senderPhone = NormalizePhoneE164(senderPhone)
	body = strings.TrimSpace(body)
	if senderUserID == "" || recipientPhone == "" || body == "" {
		return RelaySlot{}, fmt.Errorf("store: relay preview requires sender, recipient, body")
	}
	tok := newPreviewToken()
	var slot RelaySlot
	err := s.Pool.QueryRow(ctx, `
INSERT INTO relay_slots (sender_user_id, recipient_phone, outbound_body, status, contact_label, preview_token, sender_phone)
VALUES ($1::uuid, $2, $3, 'pending_confirm', $4, $5, $6)
RETURNING id::text, sender_user_id::text, COALESCE(sender_phone,''), recipient_phone, contact_label, outbound_body, status, preview_token, reply_body`,
		senderUserID, recipientPhone, body, strings.TrimSpace(label), tok, senderPhone,
	).Scan(&slot.ID, &slot.SenderUserID, &slot.SenderPhone, &slot.RecipientPhone, &slot.ContactLabel, &slot.OutboundBody, &slot.Status, &slot.PreviewToken, &slot.ReplyBody)
	return slot, err
}

// LatestPendingRelay returns the newest pending_confirm slot for this sender.
func (s *Store) LatestPendingRelay(ctx context.Context, senderUserID string) (RelaySlot, error) {
	var slot RelaySlot
	err := s.Pool.QueryRow(ctx, `
SELECT id::text, sender_user_id::text, COALESCE(sender_phone,''), recipient_phone, contact_label, outbound_body, status, preview_token, reply_body
FROM relay_slots
WHERE sender_user_id=$1::uuid AND status='pending_confirm'
ORDER BY created_at DESC
LIMIT 1`, senderUserID).Scan(
		&slot.ID, &slot.SenderUserID, &slot.SenderPhone, &slot.RecipientPhone, &slot.ContactLabel, &slot.OutboundBody, &slot.Status, &slot.PreviewToken, &slot.ReplyBody,
	)
	if err == pgx.ErrNoRows {
		return RelaySlot{}, fmt.Errorf("store: no pending relay")
	}
	return slot, err
}

// CancelPendingRelays drops unused drafts for this sender.
func (s *Store) CancelPendingRelays(ctx context.Context, senderUserID string) error {
	_, err := s.Pool.Exec(ctx, `
UPDATE relay_slots SET status='cancelled'
WHERE sender_user_id=$1::uuid AND status='pending_confirm'`, senderUserID)
	return err
}

// ConfirmRelaySend marks a preview as awaiting_reply and returns the slot to send.
func (s *Store) ConfirmRelaySend(ctx context.Context, senderUserID, previewToken string, ttl time.Duration) (RelaySlot, error) {
	if ttl <= 0 {
		ttl = 6 * time.Hour
	}
	exp := time.Now().UTC().Add(ttl)
	var slot RelaySlot
	err := s.Pool.QueryRow(ctx, `
UPDATE relay_slots SET status='awaiting_reply', expires_at=$3, opened_at=NOW()
WHERE sender_user_id=$1::uuid AND preview_token=$2 AND status='pending_confirm'
RETURNING id::text, sender_user_id::text, COALESCE(sender_phone,''), recipient_phone, contact_label, outbound_body, status, preview_token, reply_body, expires_at`,
		senderUserID, strings.TrimSpace(previewToken), exp,
	).Scan(&slot.ID, &slot.SenderUserID, &slot.SenderPhone, &slot.RecipientPhone, &slot.ContactLabel, &slot.OutboundBody, &slot.Status, &slot.PreviewToken, &slot.ReplyBody, &slot.ExpiresAt)
	if err == pgx.ErrNoRows {
		return RelaySlot{}, fmt.Errorf("store: preview not found or already used")
	}
	return slot, err
}

// OpenRelayForRecipient returns the newest non-expired awaiting_reply slot for this phone.
func (s *Store) OpenRelayForRecipient(ctx context.Context, recipientPhone string) (RelaySlot, error) {
	recipientPhone = NormalizePhoneE164(recipientPhone)
	var slot RelaySlot
	err := s.Pool.QueryRow(ctx, `
SELECT id::text, sender_user_id::text, COALESCE(sender_phone,''), recipient_phone, contact_label, outbound_body, status, preview_token, reply_body, expires_at
FROM relay_slots
WHERE recipient_phone=$1 AND status='awaiting_reply'
  AND (expires_at IS NULL OR expires_at > NOW())
ORDER BY created_at DESC
LIMIT 1`, recipientPhone).Scan(
		&slot.ID, &slot.SenderUserID, &slot.SenderPhone, &slot.RecipientPhone, &slot.ContactLabel, &slot.OutboundBody, &slot.Status, &slot.PreviewToken, &slot.ReplyBody, &slot.ExpiresAt,
	)
	if err == pgx.ErrNoRows {
		return RelaySlot{}, fmt.Errorf("store: no open relay")
	}
	return slot, err
}

// RecordRelayReply stores the reply text; keeps status awaiting_reply so related follow-ups
// can still notify the sender until expires_at.
func (s *Store) RecordRelayReply(ctx context.Context, slotID, reply string) error {
	_, err := s.Pool.Exec(ctx, `
UPDATE relay_slots SET reply_body=$2
WHERE id=$1::uuid AND status='awaiting_reply'`, slotID, strings.TrimSpace(reply))
	return err
}

var relayStop = map[string]bool{
	"a": true, "an": true, "the": true, "to": true, "for": true, "and": true, "or": true,
	"of": true, "in": true, "on": true, "at": true, "is": true, "are": true, "be": true,
	"please": true, "hi": true, "hey": true, "hello": true, "from": true, "with": true,
	"me": true, "my": true, "you": true, "your": true, "i": true, "we": true, "they": true,
	"this": true, "that": true, "it": true, "as": true, "by": true, "if": true,
}

var relayAck = []string{
	"ok", "okay", "yes", "yep", "yeah", "sure", "done", "noted", "received", "got it",
	"will do", "on my way", "coming", "confirmed", "confirm", "sawa", "ndio", "poa",
	"copy", "roger", "understood", "will", "sorting", "sorted", "done deal",
}

// RelayRelated reports whether a recipient message is about an open outbound relay
// (so the sender should be notified). Unrelated chats with Kiki must return false.
func RelayRelated(outbound, reply string) bool {
	out := strings.TrimSpace(strings.ToLower(reply))
	if out == "" {
		return false
	}
	words := strings.FieldsFunc(out, func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
	})
	// Short acknowledgements while a slot is open count as related.
	if len(words) <= 14 {
		for _, a := range relayAck {
			if out == a || strings.HasPrefix(out, a+" ") || strings.Contains(out, " "+a+" ") || strings.HasSuffix(out, " "+a) {
				return true
			}
		}
	}
	outTokens := significantTokens(outbound)
	repTokens := significantTokens(reply)
	if len(outTokens) == 0 || len(repTokens) == 0 {
		return false
	}
	hits := 0
	for t := range repTokens {
		if outTokens[t] {
			hits++
		}
	}
	// One solid overlap (token len>=4) or two shorter overlaps → related.
	if hits >= 2 {
		return true
	}
	if hits == 1 {
		for t := range repTokens {
			if outTokens[t] && len(t) >= 4 {
				return true
			}
		}
	}
	return false
}

func significantTokens(s string) map[string]bool {
	s = strings.ToLower(s)
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
	})
	out := make(map[string]bool)
	for _, p := range parts {
		if len(p) < 3 || relayStop[p] {
			continue
		}
		out[p] = true
	}
	return out
}
