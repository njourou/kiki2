package hermes

import "testing"

func TestParseRunUsageRootAndNested(t *testing.T) {
	p, c := parseRunUsage([]byte(`{"input_tokens":5000,"output_tokens":2000}`))
	if p != 5000 || c != 2000 {
		t.Fatalf("root got %d %d", p, c)
	}
	p, c = parseRunUsage([]byte(`{"usage":{"prompt_tokens":100,"completion_tokens":50}}`))
	if p != 100 || c != 50 {
		t.Fatalf("nested got %d %d", p, c)
	}
	p, c = parseRunUsage([]byte(`{"total_tokens":7000}`))
	if p != 7000 || c != 0 {
		t.Fatalf("total got %d %d", p, c)
	}
}

func TestTrimTrailingJunk(t *testing.T) {
	if got := trimTrailingJunk("Hello world\n["); got != "Hello world" {
		t.Fatalf("got %q", got)
	}
	if got := trimTrailingJunk("Hi\nMEMORY_OPS:["); got != "Hi" {
		t.Fatalf("got %q", got)
	}
}
