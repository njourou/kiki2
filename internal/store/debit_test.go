package store

import (
	"context"
	"testing"
)

func TestDebitMessageFreeThenPaid(t *testing.T) {
	ctx := context.Background()
	mem := NewMemoryStore()
	user, err := mem.UpsertUserByPhone(ctx, "+254700000099", "Quota", "user")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		d, err := mem.DebitMessage(ctx, user.ID, user.PhoneE164, 0)
		if err != nil || !d.Allowed || d.Source != "free" {
			t.Fatalf("free %d: %+v err=%v", i, d, err)
		}
	}
	d, err := mem.DebitMessage(ctx, user.ID, user.PhoneE164, 0)
	if err != nil {
		t.Fatal(err)
	}
	if d.Allowed {
		t.Fatal("expected block with no paid credits")
	}
	_, _ = mem.GrantTokenCredits(ctx, user.ID, 50)
	d, err = mem.DebitMessage(ctx, user.ID, user.PhoneE164, 0)
	if err != nil || !d.Allowed || d.Source != "paid" {
		t.Fatalf("paid debit: %+v err=%v", d, err)
	}
	if d.PackUsed != 1 || d.PaidBalance != 49 {
		t.Fatalf("pack/bal: %+v", d)
	}
}

func TestDebitMessageUnlimitedGroup(t *testing.T) {
	ctx := context.Background()
	mem := NewMemoryStore()
	d, err := mem.DebitMessage(ctx, "any", "g:120363430205015932", -1)
	if err != nil || !d.Allowed || d.Source != "unlimited" {
		t.Fatalf("%+v err=%v", d, err)
	}
}
