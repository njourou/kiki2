package job

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/njourou/kiki2/internal/hermes"
	"github.com/njourou/kiki2/internal/memory"
	"github.com/njourou/kiki2/internal/queue"
	"github.com/njourou/kiki2/internal/sandbox"
	"github.com/njourou/kiki2/internal/store"
	"github.com/njourou/kiki2/internal/workspace"
)

type captureHermes struct {
	lastSys string
	reply   string
}

func (c *captureHermes) Chat(_ context.Context, msgs []hermes.Message) (hermes.TurnResult, error) {
	if len(msgs) > 0 && msgs[0].Role == "system" {
		c.lastSys = msgs[0].Content
	}
	return hermes.TurnResult{Reply: c.reply, PromptTokens: 1, CompletionTokens: 1}, nil
}

func (c *captureHermes) ChatTools(ctx context.Context, msgs []hermes.Message, _ []hermes.ToolDef) (hermes.TurnResult, error) {
	return c.Chat(ctx, msgs)
}

func TestFreshStartCueOnce(t *testing.T) {
	mem := store.NewMemoryStore()
	ctx := context.Background()
	_ = mem.UpsertLegacyRoster(ctx, "+254723880313", "Leslie", "leslie", "v1")
	user, err := mem.UpsertUserByPhone(ctx, "+254723880313", "Leslie", "user")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	sandbox.SetSessionWorkspaceDirOverride(filepath.Join(root, "session-ws"))
	t.Cleanup(func() { sandbox.SetSessionWorkspaceDirOverride("") })
	ws := &workspace.Manager{Root: root}
	h := &captureHermes{reply: "Hey Leslie — clean slate on the new setup, sorry about the reset. What do you need?"}
	p := &Pipeline{
		Store:      mem,
		Memory:     &memory.Retriever{Store: mem},
		Workspaces: ws,
		Hermes:     h,
		OwnerPhone: "+254796225259",
	}
	job := queue.Job{
		ID: "j1", UserID: user.ID,
		Messages: []queue.Inbound{{
			UserID: user.ID, Phone: user.PhoneE164, Body: "hi",
			ProviderMsgID: "m1", ReceivedAt: time.Now(),
		}},
		CreatedAt: time.Now(),
	}
	res, err := p.Run(ctx, user, job)
	if err != nil {
		t.Fatal(err)
	}
	if res.Reply == "" {
		t.Fatal("empty reply")
	}
	if !strings.Contains(h.lastSys, "One-time fresh-start") {
		t.Fatalf("expected fresh-start cue in system prompt")
	}
	_, needs, _ := mem.LegacyFreshStart(ctx, user.PhoneE164)
	if needs {
		t.Fatal("expected ack after successful reply")
	}
	h.lastSys = ""
	job.Messages[0].ProviderMsgID = "m2"
	job.Messages[0].Body = "hi again"
	_, err = p.Run(ctx, user, job)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(h.lastSys, "One-time fresh-start") {
		t.Fatal("cue must not repeat after ack")
	}
}

func TestFreshStartCueText(t *testing.T) {
	s := freshStartCue("Leslie")
	if !strings.Contains(s, "Leslie") || !strings.Contains(s, "Kiki1") {
		t.Fatalf("bad cue: %s", s)
	}
}
