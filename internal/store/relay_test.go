package store

import "testing"

func TestRelayRelated(t *testing.T) {
	outbound := "Hi Collins — Ayuma asks you to pick her up from Westlands at 5pm today. Please confirm."
	cases := []struct {
		name  string
		reply string
		want  bool
	}{
		{"ack ok", "ok", true},
		{"ack sawa", "sawa, on my way", true},
		{"confirm pickup", "I'll pick her from Westlands at 5", true},
		{"unrelated weather", "what's the weather in Nairobi tomorrow?", false},
		{"unrelated shopping", "remind me to buy milk later", false},
		{"unrelated greeting only long", "hey kiki can you help me draft an email to my landlord about rent?", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := RelayRelated(outbound, tc.reply)
			if got != tc.want {
				t.Fatalf("RelayRelated(%q)=%v want %v", tc.reply, got, tc.want)
			}
		})
	}
}
