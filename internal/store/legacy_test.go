package store

import (
	"context"
	"testing"
)

func TestNormalizePhoneE164(t *testing.T) {
	cases := []struct{ in, want string }{
		{"+254723880313", "+254723880313"},
		{"254723880313", "+254723880313"},
		{"0723880313", "+254723880313"},
		{"bad", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := NormalizePhoneE164(tc.in); got != tc.want {
			t.Fatalf("NormalizePhoneE164(%q)=%q want %q", tc.in, got, tc.want)
		}
	}
}

func TestMemoryLegacyFreshStartAck(t *testing.T) {
	m := NewMemoryStore()
	ctx := context.Background()
	if err := m.UpsertLegacyRoster(ctx, "254723880313", "Leslie", "leslie", "v1"); err != nil {
		t.Fatal(err)
	}
	name, needs, err := m.LegacyFreshStart(ctx, "+254723880313")
	if err != nil || !needs || name != "Leslie" {
		t.Fatalf("got name=%q needs=%v err=%v", name, needs, err)
	}
	if err := m.MarkFreshStartAck(ctx, "+254723880313"); err != nil {
		t.Fatal(err)
	}
	_, needs, err = m.LegacyFreshStart(ctx, "+254723880313")
	if err != nil || needs {
		t.Fatalf("expected ack cleared, needs=%v err=%v", needs, err)
	}
}
