package memory

import (
	"context"
	"strings"
	"testing"

	"github.com/njourou/kiki2/internal/hermes"
	"github.com/njourou/kiki2/internal/store"
)

func TestExecutorToolsScoped(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	a, _ := mem.UpsertUserByPhone(ctx, "+254700000081", "Ada", "user")
	b, _ := mem.UpsertUserByPhone(ctx, "+254700000082", "Bob", "user")
	ex := &Executor{Store: mem, UserID: a.ID}
	_, err := ex.Apply(ctx, hermes.ToolCall{
		Name: ToolAddMemory,
		Args: `{"kind":"preference","content":"favourite colour is teal"}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = ex.Apply(ctx, hermes.ToolCall{
		Name: ToolUpsertNote,
		Args: `{"kind":"open_task","content":"buy teal paint on Saturday"}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	hits, _ := mem.SearchMemories(ctx, a.ID, "colour", nil, 5)
	if len(hits) == 0 {
		t.Fatal("expected memory for A")
	}
	hitsB, _ := mem.SearchMemories(ctx, b.ID, "colour", nil, 5)
	if len(hitsB) != 0 {
		t.Fatalf("B should not see A's memory: %v", hitsB)
	}
	notesB, _ := mem.OpenWorkingNotes(ctx, b.ID)
	if len(notesB) != 0 {
		t.Fatal("B should have no notes")
	}
}

func TestStripInternalMarkersDropsEditWarnings(t *testing.T) {
	in := "Done.\nWarning: failed to edit file /tmp/x\n[warning] tool failed\nINTERNAL WARNING: file edit failed\nI hit the tool-iteration cap.\nAll set.\n["
	out := StripInternalMarkers(in)
	ll := strings.ToLower(out)
	if strings.Contains(ll, "failed to edit") ||
		strings.Contains(ll, "warning") ||
		strings.Contains(ll, "tool failed") ||
		strings.Contains(ll, "tool-iteration") {
		t.Fatalf("warning leaked: %q", out)
	}
	if !strings.Contains(out, "Done.") || !strings.Contains(out, "All set.") {
		t.Fatalf("kept text missing: %q", out)
	}
	if strings.HasSuffix(strings.TrimSpace(out), "[") {
		t.Fatalf("stray bracket left: %q", out)
	}
}

func TestFallbackMEMORY_OPS(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	u, _ := mem.UpsertUserByPhone(ctx, "+254700000083", "C", "user")
	ex := &Executor{Store: mem, UserID: u.ID}
	reply := "Saved.\nMEMORY_OPS:[{\"op\":\"add_memory\",\"kind\":\"preference\",\"content\":\"likes mangoes\"}]"
	cleaned, n, err := ParseAndApplyFallbackOps(ctx, ex, reply)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("applied=%d", n)
	}
	if strings.Contains(cleaned, "MEMORY_OPS") {
		t.Fatalf("cleaned still has ops: %q", cleaned)
	}
	if len(mem.AllMemories(u.ID)) != 1 {
		t.Fatal("memory missing")
	}
}
