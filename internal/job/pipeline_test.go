package job

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/njourou/kiki2/internal/gateway"
	"github.com/njourou/kiki2/internal/hermes"
	"github.com/njourou/kiki2/internal/memory"
	"github.com/njourou/kiki2/internal/queue"
	"github.com/njourou/kiki2/internal/sandbox"
	"github.com/njourou/kiki2/internal/store"
	"github.com/njourou/kiki2/internal/workspace"
)

func TestPipelineSmoke(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	user, err := mem.UpsertUserByPhone(ctx, "+254700000001", "Demo", "user")
	if err != nil {
		t.Fatal(err)
	}
	_ = mem.UpsertWorkingNote(ctx, user.ID, "open_task", "Book bus to Kisumu Friday")

	root := t.TempDir()
	ws := &workspace.Manager{Root: root}
	sandbox.SetSessionWorkspaceDirOverride(filepath.Join(root, "session-ws"))
	t.Cleanup(func() { sandbox.SetSessionWorkspaceDirOverride("") })
	fake := gateway.NewFakeAdapter()
	p := &Pipeline{
		Store:      mem,
		Memory:     &memory.Retriever{Store: mem},
		Workspaces: ws,
		Hermes:     hermes.Stub{Reply: "Got it — I'll keep the Kisumu booking on your open tasks."},
		Outbound:   fake,
	}
	job := queue.Job{
		ID: "j1", UserID: user.ID,
		Messages:  []queue.Inbound{{UserID: user.ID, Phone: user.PhoneE164, Body: "remind me about the bus", ReceivedAt: time.Now()}},
		CreatedAt: time.Now(),
	}
	res, err := p.Run(ctx, user, job)
	if err != nil {
		t.Fatal(err)
	}
	if res.Reply == "" {
		t.Fatal("empty reply")
	}
	sent := fake.SentTo(user.PhoneE164)
	if len(sent) != 1 {
		t.Fatalf("sent=%d", len(sent))
	}
	idx, err := ws.ReadLibraryIndex(user.WorkspaceID)
	if err != nil || idx == "" {
		t.Fatalf("library index missing: %v %q", err, idx)
	}
}

func TestMaxToolLoops(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	user, _ := mem.UpsertUserByPhone(ctx, "+254700000010", "Loop", "user")
	root := t.TempDir()
	ws := &workspace.Manager{Root: root}
	sandbox.SetSessionWorkspaceDirOverride(filepath.Join(root, "session-ws"))
	t.Cleanup(func() { sandbox.SetSessionWorkspaceDirOverride("") })
	loop := &hermes.LoopStub{}
	p := &Pipeline{
		Store:        mem,
		Memory:       &memory.Retriever{Store: mem},
		Workspaces:   ws,
		Hermes:       loop,
		MaxToolLoops: 3,
	}
	job := queue.Job{
		ID: "j-loop", UserID: user.ID,
		Messages:  []queue.Inbound{{UserID: user.ID, Phone: user.PhoneE164, Body: "search forever", ReceivedAt: time.Now()}},
		CreatedAt: time.Now(),
	}
	res, err := p.Run(ctx, user, job)
	if err != nil {
		t.Fatal(err)
	}
	// 3 tool loops + 1 wrap-up synthesis turn.
	if loop.Calls != 4 {
		t.Fatalf("expected 4 hermes calls, got %d", loop.Calls)
	}
	if res.ToolLoops != 3 {
		t.Fatalf("toolLoops=%d", res.ToolLoops)
	}
	if strings.TrimSpace(res.Reply) == "" || strings.Contains(strings.ToLower(res.Reply), "tool-loop") {
		t.Fatalf("reply=%q", res.Reply)
	}
}

func TestMessageQuotaBlocks(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	user, _ := mem.UpsertUserByPhone(ctx, "+254700000011", "Budget", "user")
	for i := 0; i < 20; i++ {
		d, err := mem.DebitMessage(ctx, user.ID, user.PhoneE164, 0)
		if err != nil || !d.Allowed {
			t.Fatalf("setup debit %d: allowed=%v err=%v", i, d.Allowed, err)
		}
	}
	user, _ = mem.GetUserByID(ctx, user.ID)

	root := t.TempDir()
	ws := &workspace.Manager{Root: root}
	sandbox.SetSessionWorkspaceDirOverride(filepath.Join(root, "session-ws"))
	t.Cleanup(func() { sandbox.SetSessionWorkspaceDirOverride("") })
	fake := gateway.NewFakeAdapter()
	loop := &hermes.LoopStub{}
	p := &Pipeline{
		Store:      mem,
		Memory:     &memory.Retriever{Store: mem},
		Workspaces: ws,
		Hermes:     loop,
		Outbound:   fake,
	}
	job := queue.Job{
		ID: "j-budget", UserID: user.ID,
		Messages:  []queue.Inbound{{UserID: user.ID, Phone: user.PhoneE164, Body: "hello", ReceivedAt: time.Now()}},
		CreatedAt: time.Now(),
	}
	res, err := p.Run(ctx, user, job)
	if err != nil {
		t.Fatal(err)
	}
	if !res.BudgetBlocked {
		t.Fatal("expected budget block")
	}
	if loop.Calls != 0 {
		t.Fatalf("hermes should not be called, calls=%d", loop.Calls)
	}
	if !strings.Contains(res.Reply, "Reply *1*") {
		t.Fatalf("reply=%q", res.Reply)
	}
	if strings.Contains(strings.ToLower(res.Reply), "free chat") {
		t.Fatalf("must not say free chats: %q", res.Reply)
	}
}

func TestCancelAbortsInFlight(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	user, _ := mem.UpsertUserByPhone(ctx, "+254700000013", "C", "user")
	root := t.TempDir()
	ws := &workspace.Manager{Root: root}
	sandbox.SetSessionWorkspaceDirOverride(filepath.Join(root, "session-ws"))
	t.Cleanup(func() { sandbox.SetSessionWorkspaceDirOverride("") })

	slow := &hermes.SlowStub{Delay: 2 * time.Second, Reply: "should not finish"}
	p := &Pipeline{
		Store:      mem,
		Memory:     &memory.Retriever{Store: mem},
		Workspaces: ws,
		Hermes:     slow,
	}
	job := queue.Job{
		ID: "j-cancel", UserID: user.ID,
		Messages:  []queue.Inbound{{UserID: user.ID, Phone: user.PhoneE164, Body: "write a long essay", ReceivedAt: time.Now()}},
		CreatedAt: time.Now(),
	}
	inject := make(chan queue.Inbound, 1)
	go func() {
		time.Sleep(200 * time.Millisecond)
		inject <- queue.Inbound{UserID: user.ID, Phone: user.PhoneE164, Body: "stop", CancelJob: true, ReceivedAt: time.Now()}
		close(inject)
	}()
	res, _, err := p.RunWithInject(ctx, user, job, inject)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Cancelled {
		t.Fatalf("expected cancelled, reply=%q", res.Reply)
	}
}

func TestWithBudgetNoticeKeepsPartial(t *testing.T) {
	out := withBudgetNotice("Here is what I drafted so far.")
	if !strings.Contains(out, "drafted so far") {
		t.Fatalf("lost partial: %q", out)
	}
	if !strings.Contains(out, "Reply *1*") {
		t.Fatalf("missing limit note: %q", out)
	}
	if withBudgetNotice("") != budgetReply {
		t.Fatal("empty should be limit-only")
	}
}

func TestHeuristicMemoryPersist(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	user, _ := mem.UpsertUserByPhone(ctx, "+254700000012", "Ada", "user")
	root := t.TempDir()
	ws := &workspace.Manager{Root: root}
	sandbox.SetSessionWorkspaceDirOverride(filepath.Join(root, "session-ws"))
	t.Cleanup(func() { sandbox.SetSessionWorkspaceDirOverride("") })
	p := &Pipeline{
		Store:      mem,
		Memory:     &memory.Retriever{Store: mem},
		Workspaces: ws,
		Hermes:     hermes.Stub{Reply: "Got it, Ada — teal noted and paint task saved."},
	}
	body := "My name is Ada and my favourite colour is teal — remember that, and add an open task: buy teal paint on Saturday."
	job := queue.Job{
		ID: "j-mem", UserID: user.ID,
		Messages:  []queue.Inbound{{UserID: user.ID, Phone: user.PhoneE164, Body: body, ReceivedAt: time.Now()}},
		CreatedAt: time.Now(),
	}
	if _, err := p.Run(ctx, user, job); err != nil {
		t.Fatal(err)
	}
	notes, _ := mem.OpenWorkingNotes(ctx, user.ID)
	if len(notes) == 0 {
		t.Fatal("expected open working note")
	}
	foundTask := false
	for _, n := range notes {
		if strings.Contains(strings.ToLower(n.Content), "teal paint") {
			foundTask = true
		}
	}
	if !foundTask {
		t.Fatalf("notes=%v", notes)
	}
	mems := mem.AllMemories(user.ID)
	if len(mems) == 0 {
		t.Fatal("expected long-term memory")
	}
}
