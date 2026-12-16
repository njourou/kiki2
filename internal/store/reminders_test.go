package store

import (
	"context"
	"testing"
	"time"
)

func TestParseReminderFireAtRelative(t *testing.T) {
	now := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	got, err := ParseReminderFireAt("in 30 minutes", now)
	if err != nil {
		t.Fatal(err)
	}
	want := now.Add(30 * time.Minute)
	if !got.Equal(want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestParseReminderFireAtNairobiClock(t *testing.T) {
	loc := time.FixedZone("EAT", 3*3600)
	now := time.Date(2026, 11, 28, 8, 0, 0, 0, loc) // 08:00 EAT
	got, err := ParseReminderFireAt("15:30", now)
	if err != nil {
		t.Fatal(err)
	}
	local := got.In(loc)
	if local.Hour() != 15 || local.Minute() != 30 {
		t.Fatalf("got %v", local)
	}
}

func TestParseReminderFireAtEATSuffix(t *testing.T) {
	loc := time.FixedZone("EAT", 3*3600)
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, loc)
	got, err := ParseReminderFireAt("2026-12-06 09:00 EAT", now)
	if err != nil {
		t.Fatal(err)
	}
	local := got.In(loc)
	if local.Year() != 2026 || local.Month() != 12 || local.Day() != 6 || local.Hour() != 9 || local.Minute() != 0 {
		t.Fatalf("got %v", local)
	}
}

func TestNextReminderFireWeekly(t *testing.T) {
	loc, _ := time.LoadLocation("Africa/Nairobi")
	fire := time.Date(2026, 12, 6, 9, 0, 0, 0, loc)
	next, ok := NextReminderFire(fire, "weekly", "Africa/Nairobi")
	if !ok {
		t.Fatal("expected ok")
	}
	local := next.In(loc)
	if local.Day() != 13 || local.Hour() != 9 {
		t.Fatalf("got %v", local)
	}
}

func TestMemoryStoreReminders(t *testing.T) {
	m := NewMemoryStore()
	ctx := context.Background()
	u, err := m.UpsertUserByPhone(ctx, "+254700000001", "Test", "user")
	if err != nil {
		t.Fatal(err)
	}
	fire := time.Now().Add(time.Minute)
	r, err := m.ScheduleReminder(ctx, u.ID, u.PhoneE164, "Buy milk", fire, "Africa/Nairobi", "")
	if err != nil {
		t.Fatal(err)
	}
	list, err := m.ListPendingReminders(ctx, u.ID, 10)
	if err != nil || len(list) != 1 {
		t.Fatalf("list=%v err=%v", list, err)
	}
	if err := m.CancelReminder(ctx, u.ID, r.ID); err != nil {
		t.Fatal(err)
	}
}

func TestMemoryStoreWeeklyClaimReschedules(t *testing.T) {
	m := NewMemoryStore()
	ctx := context.Background()
	u, err := m.UpsertUserByPhone(ctx, "+254700000002", "Test2", "user")
	if err != nil {
		t.Fatal(err)
	}
	fire := time.Now().Add(-time.Minute)
	r, err := m.ScheduleReminder(ctx, u.ID, u.PhoneE164, "Meet Benjamin", fire, "Africa/Nairobi", "weekly")
	if err != nil {
		t.Fatal(err)
	}
	due, err := m.ClaimDueReminders(ctx, 10)
	if err != nil || len(due) != 1 {
		t.Fatalf("due=%v err=%v", due, err)
	}
	list, err := m.ListPendingReminders(ctx, u.ID, 10)
	if err != nil || len(list) != 1 {
		t.Fatalf("pending after claim=%v err=%v", list, err)
	}
	if !list[0].FireAt.After(time.Now()) {
		t.Fatalf("expected next fire in future, got %v", list[0].FireAt)
	}
	if list[0].ID != r.ID {
		t.Fatalf("expected same reminder id")
	}
}
