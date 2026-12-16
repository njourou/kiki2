package store

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type Reminder struct {
	ID         string
	UserID     string
	PhoneE164  string
	Body       string
	FireAt     time.Time
	Timezone   string
	Recurrence string // "", "daily", "weekly"
	Status     string
	CreatedAt  time.Time
	FiredAt    *time.Time
}

// NormalizeReminderRecurrence maps model/MEMORY_OPS values to stored forms.
// Unknown values return ("", error).
func NormalizeReminderRecurrence(raw string) (string, error) {
	r := strings.ToLower(strings.TrimSpace(raw))
	switch r {
	case "", "once", "one-shot", "oneshot", "none":
		return "", nil
	case "daily", "every day", "day":
		return "daily", nil
	case "weekly", "every week", "week":
		return "weekly", nil
	default:
		return "", fmt.Errorf("unsupported recurrence %q (use daily or weekly)", raw)
	}
}

// NextReminderFire advances fireAt by one recurrence period in timezone.
func NextReminderFire(fireAt time.Time, recurrence, timezone string) (time.Time, bool) {
	rec, err := NormalizeReminderRecurrence(recurrence)
	if err != nil || rec == "" {
		return time.Time{}, false
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil || timezone == "" {
		loc = time.FixedZone("EAT", 3*3600)
	}
	local := fireAt.In(loc)
	var next time.Time
	switch rec {
	case "daily":
		next = local.AddDate(0, 0, 1)
	case "weekly":
		next = local.AddDate(0, 0, 7)
	default:
		return time.Time{}, false
	}
	return next.UTC(), true
}

func (s *Store) ScheduleReminder(ctx context.Context, userID, phone, body string, fireAt time.Time, timezone, recurrence string) (Reminder, error) {
	body = strings.TrimSpace(body)
	phone = NormalizePhoneE164(phone)
	if userID == "" || phone == "" || body == "" {
		return Reminder{}, fmt.Errorf("store: reminder user, phone, body required")
	}
	if fireAt.IsZero() || fireAt.Before(time.Now().Add(-30*time.Second)) {
		return Reminder{}, fmt.Errorf("store: fire_at must be in the future")
	}
	if strings.TrimSpace(timezone) == "" {
		timezone = "Africa/Nairobi"
	}
	rec, err := NormalizeReminderRecurrence(recurrence)
	if err != nil {
		return Reminder{}, err
	}
	const q = `
INSERT INTO reminders (user_id, phone_e164, body, fire_at, timezone, recurrence, status)
VALUES ($1::uuid, $2, $3, $4, $5, $6, 'pending')
RETURNING id::text, user_id::text, phone_e164, body, fire_at, timezone, recurrence, status, created_at, fired_at`
	var r Reminder
	err = s.Pool.QueryRow(ctx, q, userID, phone, body, fireAt.UTC(), timezone, rec).Scan(
		&r.ID, &r.UserID, &r.PhoneE164, &r.Body, &r.FireAt, &r.Timezone, &r.Recurrence, &r.Status, &r.CreatedAt, &r.FiredAt,
	)
	return r, err
}

func (s *Store) ListPendingReminders(ctx context.Context, userID string, limit int) ([]Reminder, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.Pool.Query(ctx, `
SELECT id::text, user_id::text, phone_e164, body, fire_at, timezone, recurrence, status, created_at, fired_at
FROM reminders
WHERE user_id=$1::uuid AND status='pending'
ORDER BY fire_at ASC
LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Reminder
	for rows.Next() {
		var r Reminder
		if err := rows.Scan(&r.ID, &r.UserID, &r.PhoneE164, &r.Body, &r.FireAt, &r.Timezone, &r.Recurrence, &r.Status, &r.CreatedAt, &r.FiredAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListRecentFiredReminders returns recently delivered reminders (one-shot fired, or recurring with fired_at set).
func (s *Store) ListRecentFiredReminders(ctx context.Context, userID string, limit int) ([]Reminder, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := s.Pool.Query(ctx, `
SELECT id::text, user_id::text, phone_e164, body, fire_at, timezone, recurrence, status, created_at, fired_at
FROM reminders
WHERE user_id=$1::uuid AND fired_at IS NOT NULL
ORDER BY fired_at DESC
LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Reminder
	for rows.Next() {
		var r Reminder
		if err := rows.Scan(&r.ID, &r.UserID, &r.PhoneE164, &r.Body, &r.FireAt, &r.Timezone, &r.Recurrence, &r.Status, &r.CreatedAt, &r.FiredAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CancelReminder(ctx context.Context, userID, reminderID string) error {
	reminderID = strings.TrimSpace(reminderID)
	if reminderID == "" {
		return fmt.Errorf("store: reminder id required")
	}
	tag, err := s.Pool.Exec(ctx, `
UPDATE reminders SET status='cancelled'
WHERE id=$1::uuid AND user_id=$2::uuid AND status='pending'`, reminderID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("store: reminder not found or already fired")
	}
	return nil
}

func (s *Store) CancelReminderByBody(ctx context.Context, userID, substr string) (int64, error) {
	substr = strings.TrimSpace(substr)
	if substr == "" {
		return 0, fmt.Errorf("store: content_contains required")
	}
	tag, err := s.Pool.Exec(ctx, `
UPDATE reminders SET status='cancelled'
WHERE user_id=$1::uuid AND status='pending' AND body ILIKE '%' || $2 || '%'`, userID, substr)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ClaimDueReminders claims due pending reminders for delivery.
// One-shot rows become status=fired. Recurring rows stay pending and fire_at advances.
func (s *Store) ClaimDueReminders(ctx context.Context, limit int) ([]Reminder, error) {
	if limit <= 0 {
		limit = 50
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
SELECT id::text, user_id::text, phone_e164, body, fire_at, timezone, recurrence, status, created_at, fired_at
FROM reminders
WHERE status='pending' AND fire_at <= NOW()
ORDER BY fire_at ASC
LIMIT $1
FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return nil, err
	}
	var due []Reminder
	for rows.Next() {
		var r Reminder
		if err := rows.Scan(&r.ID, &r.UserID, &r.PhoneE164, &r.Body, &r.FireAt, &r.Timezone, &r.Recurrence, &r.Status, &r.CreatedAt, &r.FiredAt); err != nil {
			rows.Close()
			return nil, err
		}
		due = append(due, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(due) == 0 {
		return nil, tx.Commit(ctx)
	}
	now := time.Now().UTC()
	for i, r := range due {
		if next, ok := NextReminderFire(r.FireAt, r.Recurrence, r.Timezone); ok {
			// Skip missed periods if the worker was down.
			for !next.After(now) {
				n2, ok2 := NextReminderFire(next, r.Recurrence, r.Timezone)
				if !ok2 {
					break
				}
				next = n2
			}
			if _, err := tx.Exec(ctx, `
UPDATE reminders SET fire_at=$2, fired_at=NOW()
WHERE id=$1::uuid AND status='pending'`, r.ID, next); err != nil {
				return nil, err
			}
			due[i].FireAt = next
			due[i].Status = "pending"
			t := now
			due[i].FiredAt = &t
			continue
		}
		if _, err := tx.Exec(ctx, `
UPDATE reminders SET status='fired', fired_at=NOW()
WHERE id=$1::uuid AND status='pending'`, r.ID); err != nil {
			return nil, err
		}
		due[i].Status = "fired"
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return due, nil
}

// stripFireAtTZSuffix removes trailing EAT / Africa/Nairobi-style tokens models often append.
func stripFireAtTZSuffix(raw string) string {
	raw = strings.TrimSpace(raw)
	fields := strings.Fields(raw)
	if len(fields) < 2 {
		return raw
	}
	last := fields[len(fields)-1]
	up := strings.ToUpper(last)
	known := map[string]bool{
		"EAT": true, "UTC": true, "GMT": true, "EST": true, "EDT": true,
		"CST": true, "CDT": true, "MST": true, "MDT": true, "PST": true, "PDT": true,
		"WAT": true, "CAT": true, "SAST": true, "BST": true, "CET": true, "CEST": true,
	}
	if known[up] || strings.Contains(last, "/") {
		return strings.Join(fields[:len(fields)-1], " ")
	}
	return raw
}

// ParseReminderFireAt accepts RFC3339 / common Nairobi-local forms. Returns UTC.
func ParseReminderFireAt(raw string, now time.Time) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, fmt.Errorf("fire_at required")
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.UTC(), nil
	}
	loc, err := time.LoadLocation("Africa/Nairobi")
	if err != nil {
		loc = time.FixedZone("EAT", 3*3600)
	}
	nowLocal := now.In(loc)
	candidates := []string{raw, stripFireAtTZSuffix(raw)}
	layouts := []string{
		"2006-01-02 15:04",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04",
		"02/01/2006 15:04",
		"2 Jan 2006 15:04",
		"Jan 2 2006 3:04PM",
		"15:04",
		"3:04PM",
		"3:04 PM",
	}
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		for _, layout := range layouts {
			if t, err := time.ParseInLocation(layout, candidate, loc); err == nil {
				if layout == "15:04" || layout == "3:04PM" || layout == "3:04 PM" {
					t = time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), t.Hour(), t.Minute(), 0, 0, loc)
					if !t.After(nowLocal) {
						t = t.Add(24 * time.Hour)
					}
				}
				return t.UTC(), nil
			}
		}
	}
	// relative: in 20m / in 2 hours / in 1 day
	low := strings.ToLower(raw)
	if strings.HasPrefix(low, "in ") {
		rest := strings.TrimSpace(low[3:])
		var n int
		var unit string
		if _, err := fmt.Sscanf(rest, "%d %s", &n, &unit); err == nil && n > 0 {
			unit = strings.TrimSuffix(unit, "s")
			switch unit {
			case "minute", "min", "m":
				return now.Add(time.Duration(n) * time.Minute).UTC(), nil
			case "hour", "hr", "h":
				return now.Add(time.Duration(n) * time.Hour).UTC(), nil
			case "day", "d":
				return now.Add(time.Duration(n) * 24 * time.Hour).UTC(), nil
			}
		}
	}
	return time.Time{}, fmt.Errorf("unrecognised fire_at %q — use ISO time or e.g. 2026-11-28 15:30 Africa/Nairobi", raw)
}
