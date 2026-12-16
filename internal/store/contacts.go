package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

type Contact struct {
	ID     string
	UserID string
	Label  string
	Phone  string
	Notes  string
}

func (s *Store) UpsertContact(ctx context.Context, userID, label, phone, notes string) error {
	phone = NormalizePhoneE164(phone)
	label = strings.TrimSpace(label)
	if userID == "" || label == "" || phone == "" {
		return fmt.Errorf("store: contact user, label, phone required")
	}
	_, err := s.Pool.Exec(ctx, `
INSERT INTO contacts (user_id, label, phone_e164, notes)
VALUES ($1::uuid, $2, $3, $4)
ON CONFLICT (user_id, phone_e164) DO UPDATE SET
  label = EXCLUDED.label,
  notes = EXCLUDED.notes`, userID, label, phone, strings.TrimSpace(notes))
	return err
}

func (s *Store) ListContacts(ctx context.Context, userID string) ([]Contact, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT id::text, user_id::text, label, phone_e164, notes
FROM contacts WHERE user_id=$1::uuid ORDER BY label`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Contact
	for rows.Next() {
		var c Contact
		if err := rows.Scan(&c.ID, &c.UserID, &c.Label, &c.Phone, &c.Notes); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// LatestContact returns the most recently saved contact for this user.
func (s *Store) LatestContact(ctx context.Context, userID string) (Contact, error) {
	var c Contact
	err := s.Pool.QueryRow(ctx, `
SELECT id::text, user_id::text, label, phone_e164, notes
FROM contacts WHERE user_id=$1::uuid
ORDER BY created_at DESC
LIMIT 1`, userID).Scan(&c.ID, &c.UserID, &c.Label, &c.Phone, &c.Notes)
	if err == pgx.ErrNoRows {
		return Contact{}, fmt.Errorf("store: contact not found")
	}
	return c, err
}

func (s *Store) FindContact(ctx context.Context, userID, labelOrPhone string) (Contact, error) {
	q := strings.TrimSpace(labelOrPhone)
	phone := NormalizePhoneE164(q)
	var c Contact
	var err error
	if phone != "" {
		err = s.Pool.QueryRow(ctx, `
SELECT id::text, user_id::text, label, phone_e164, notes
FROM contacts WHERE user_id=$1::uuid AND phone_e164=$2`, userID, phone).Scan(
			&c.ID, &c.UserID, &c.Label, &c.Phone, &c.Notes)
		if err == nil {
			return c, nil
		}
		if err != pgx.ErrNoRows {
			return Contact{}, err
		}
	}
	err = s.Pool.QueryRow(ctx, `
SELECT id::text, user_id::text, label, phone_e164, notes
FROM contacts WHERE user_id=$1::uuid AND lower(label)=lower($2)`, userID, q).Scan(
		&c.ID, &c.UserID, &c.Label, &c.Phone, &c.Notes)
	if err == nil {
		return c, nil
	}
	if err != pgx.ErrNoRows {
		return Contact{}, err
	}
	// Soft match: "driver" / "sister" / partial label or notes.
	err = s.Pool.QueryRow(ctx, `
SELECT id::text, user_id::text, label, phone_e164, notes
FROM contacts
WHERE user_id=$1::uuid AND (
  lower(label) LIKE '%' || lower($2) || '%'
  OR lower(notes) LIKE '%' || lower($2) || '%'
  OR lower($2) LIKE '%' || lower(label) || '%'
)
ORDER BY length(label) ASC
LIMIT 1`, userID, q).Scan(&c.ID, &c.UserID, &c.Label, &c.Phone, &c.Notes)
	if err == pgx.ErrNoRows {
		return Contact{}, fmt.Errorf("store: contact not found")
	}
	return c, err
}
