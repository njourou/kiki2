package job

import (
	"testing"

	"github.com/njourou/kiki2/internal/hermes"
	"github.com/njourou/kiki2/internal/memory"
)

func TestSessionIDForPinStableAndSensitive(t *testing.T) {
	pin := SessionPinInput{
		Tools:       memory.ToolDefs(),
		HermesURL:   "http://127.0.0.1:19642",
		HermesModel: "kiki2",
		SkillsRoot:  "/srv/kiki2/skills",
		ErrandsOn:   false,
		PromptVer:   PromptVersion,
	}
	a := SessionIDForPin("u_254700000001", pin)
	b := SessionIDForPin("u_254700000001", pin)
	if a != b {
		t.Fatalf("unstable session id: %q vs %q", a, b)
	}
	if !hasPrefix(a, "kiki2-u_254700000001-") {
		t.Fatalf("bad form: %s", a)
	}
	pin2 := pin
	pin2.Tools = append([]hermes.ToolDef{}, pin.Tools...)
	pin2.Tools = append(pin2.Tools, hermes.ToolDef{
		Type: "function",
		Function: hermes.ToolFunctionSchema{
			Name:       "brand_new_tool",
			Parameters: []byte(`{}`),
		},
	})
	c := SessionIDForPin("u_254700000001", pin2)
	if c == a {
		t.Fatal("expected session pin to change when tools change")
	}
}

func TestWorkspaceIDFromSession(t *testing.T) {
	cases := map[string]string{
		"kiki2-u_2547-abcd1234": "u_2547",
		"kiki2-u_254700000001":  "u_254700000001",
		"kiki2-abc-def-12ab34cd": "abc-def",
		"other":                 "",
	}
	for in, want := range cases {
		if got := WorkspaceIDFromSession(in); got != want {
			t.Fatalf("%q -> %q want %q", in, got, want)
		}
	}
}

func hasPrefix(s, p string) bool {
	return len(s) >= len(p) && s[:len(p)] == p
}
