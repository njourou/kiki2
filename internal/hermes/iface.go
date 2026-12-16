package hermes

import (
	"context"
	"time"
)

// Chatter is the minimal Hermes surface the worker needs.
type Chatter interface {
	Chat(ctx context.Context, messages []Message) (TurnResult, error)
}

// ToolChatter supports OpenAI-style function/tool calling.
type ToolChatter interface {
	ChatTools(ctx context.Context, messages []Message, tools []ToolDef) (TurnResult, error)
}

// Interrupter can hard-stop an in-flight Hermes agent turn.
type Interrupter interface {
	InterruptActive(ctx context.Context) error
}

// Stub always returns a fixed reply (offline tests).
type Stub struct {
	Reply string
}

func (s Stub) Chat(context.Context, []Message) (TurnResult, error) {
	reply := s.Reply
	if reply == "" {
		reply = "ok"
	}
	return TurnResult{Reply: reply, PromptTokens: 10, CompletionTokens: 2}, nil
}

func (s Stub) ChatTools(ctx context.Context, messages []Message, _ []ToolDef) (TurnResult, error) {
	return s.Chat(ctx, messages)
}

// SlowStub sleeps then replies — used to test mid-run cancel.
type SlowStub struct {
	Delay time.Duration
	Reply string
}

func (s *SlowStub) Chat(ctx context.Context, _ []Message) (TurnResult, error) {
	d := s.Delay
	if d <= 0 {
		d = time.Second
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return TurnResult{}, ctx.Err()
	case <-t.C:
		reply := s.Reply
		if reply == "" {
			reply = "done"
		}
		return TurnResult{Reply: reply, PromptTokens: 10, CompletionTokens: 2}, nil
	}
}

func (s *SlowStub) ChatTools(ctx context.Context, messages []Message, _ []ToolDef) (TurnResult, error) {
	return s.Chat(ctx, messages)
}

// LoopStub always requests another tool call — used to test MaxToolLoops.
type LoopStub struct {
	Calls int
}

func (s *LoopStub) Chat(context.Context, []Message) (TurnResult, error) {
	s.Calls++
	return TurnResult{
		PromptTokens:     5,
		CompletionTokens: 5,
		ToolCalls: []ToolCall{{
			ID:   "call_loop",
			Name: "search_memories",
			Args: `{"query":"ping"}`,
		}},
	}, nil
}

func (s *LoopStub) ChatTools(ctx context.Context, messages []Message, _ []ToolDef) (TurnResult, error) {
	return s.Chat(ctx, messages)
}
