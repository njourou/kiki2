package relayflow

import "testing"

func TestSplitContactMessage(t *testing.T) {
	cases := []struct {
		in, contact, msg string
	}{
		{"them a hey", "them", "hey"},
		{"him hey", "him", "hey"},
		{"pete hey", "pete", "hey"},
		{"pete: hello there", "pete", "hello there"},
		{"collins pick me up at 5", "collins", "pick me up at 5"},
	}
	for _, tc := range cases {
		c, m := SplitContactMessage(tc.in)
		if c != tc.contact || m != tc.msg {
			t.Fatalf("%q => (%q,%q) want (%q,%q)", tc.in, c, m, tc.contact, tc.msg)
		}
	}
}

func TestTextIntentRegex(t *testing.T) {
	for _, s := range []string{"send them a hey", "text pete hey", "message him hi", "Please text them hey"} {
		if !LooksLikeTextIntent(s) {
			t.Fatalf("should match %q", s)
		}
	}
	if LooksLikeTextIntent("how are you") {
		t.Fatal("false positive")
	}
}
