package store

import (
	"strings"
	"testing"
)

func TestFormatRelayPassAlong(t *testing.T) {
	got := FormatRelayPassAlong("Pete", "Shem", "Hey 👋")
	want := "Hey Pete — Shem asked me to pass this on:\nHey 👋"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	got = FormatRelayPassAlong("Contact +254740028870", "0796225259", "hi")
	if !strings.Contains(got, "Hey there") || !strings.Contains(got, "0796225259") || !strings.Contains(got, "hi") {
		t.Fatalf("got %q", got)
	}
}

func TestSenderDisplayLabel(t *testing.T) {
	if SenderDisplayLabel("Shem", "+254796225259") != "Shem" {
		t.Fatal("prefer name")
	}
	if SenderDisplayLabel("", "+254796225259") != "0796225259" {
		t.Fatalf("got %q", SenderDisplayLabel("", "+254796225259"))
	}
}
