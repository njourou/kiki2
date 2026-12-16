package job

import (
	"testing"

	"github.com/njourou/kiki2/internal/store"
)

func TestNeedsIdentityLore(t *testing.T) {
	cases := []struct {
		name    string
		current string
		recent  []store.Message
		want    bool
	}{
		{"plain task", "fix the typo in report.py", nil, false},
		{"who are you", "who are you?", nil, true},
		{"dating", "wanna go on a date?", nil, true},
		{"don follow-up", "what about him?", []store.Message{
			{Direction: "in", Body: "tell me about Don"},
		}, true},
		{"music", "do you like Bridget Blue", nil, true},
		{"age", "how old are you", nil, true},
		{"unrelated task", "search library for pdf scripts", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := needsIdentityLore(tc.current, tc.recent)
			if got != tc.want {
				t.Fatalf("needsIdentityLore(%q)=%v want %v", tc.current, got, tc.want)
			}
		})
	}
}

func TestBasePromptIsCompact(t *testing.T) {
	// Voice + secrecy only; capabilities come from memory.CapabilityPrompt(tools).
	if len(basePrompt) > 2800 {
		t.Fatalf("basePrompt too long: %d chars", len(basePrompt))
	}
	if len(identityLore) < 400 {
		t.Fatalf("identityLore unexpectedly short: %d", len(identityLore))
	}
}
