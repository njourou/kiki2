package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// NormalizePhoneE164 returns +digits form for Kenyan-style numbers, or empty if invalid.
func NormalizePhoneE164(raw string) string {
	d := digitsOnly(raw)
	if len(d) < 8 || len(d) > 15 {
		return ""
	}
	// Local 07… → 2547…
	if strings.HasPrefix(d, "0") && len(d) == 10 {
		d = "254" + d[1:]
	}
	if len(d) < 9 {
		return ""
	}
	return "+" + d
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (s *Store) UpsertLegacyRoster(ctx context.Context, phone, name, username, source string) error {
	phone = NormalizePhoneE164(phone)
	if phone == "" {
		return fmt.Errorf("store: invalid legacy phone")
	}
	if source == "" {
		source = "v1"
	}
	name = strings.TrimSpace(name)
	username = strings.TrimSpace(username)
	_, err := s.Pool.Exec(ctx, `
INSERT INTO legacy_roster (phone_e164, legacy_name, legacy_username, source)
VALUES ($1, $2, $3, $4)
ON CONFLICT (phone_e164) DO UPDATE SET
  legacy_name = CASE
    WHEN EXCLUDED.legacy_name <> '' THEN EXCLUDED.legacy_name
    ELSE legacy_roster.legacy_name
  END,
  legacy_username = CASE
    WHEN EXCLUDED.legacy_username <> '' THEN EXCLUDED.legacy_username
    ELSE legacy_roster.legacy_username
  END,
  source = legacy_roster.source,
  imported_at = NOW()
  -- never clear fresh_start_ack_at on re-import
`, phone, name, username, source)
	return err
}

// LegacyFreshStart reports whether this phone needs the one-time v2 greeting.
func (s *Store) LegacyFreshStart(ctx context.Context, phone string) (name string, needsAck bool, err error) {
	phone = NormalizePhoneE164(phone)
	if phone == "" {
		return "", false, nil
	}
	var n string
	var acked *string
	err = s.Pool.QueryRow(ctx, `
SELECT legacy_name, fresh_start_ack_at::text
FROM legacy_roster WHERE phone_e164=$1`, phone).Scan(&n, &acked)
	if err == pgx.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return n, acked == nil, nil
}

func (s *Store) MarkFreshStartAck(ctx context.Context, phone string) error {
	phone = NormalizePhoneE164(phone)
	if phone == "" {
		return nil
	}
	_, err := s.Pool.Exec(ctx, `
UPDATE legacy_roster SET fresh_start_ack_at = NOW()
WHERE phone_e164=$1 AND fresh_start_ack_at IS NULL`, phone)
	return err
}

// ListLegacyRosterPhones returns all roster E.164 phones (for allowlist).
func (s *Store) ListLegacyRosterPhones(ctx context.Context) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT phone_e164 FROM legacy_roster ORDER BY phone_e164`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
