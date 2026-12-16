package gateway

import (
	"context"
	"sync"
	"time"
)

// InboundMessage is a normalized WhatsApp (or test) message.
type InboundMessage struct {
	Phone         string
	ProviderMsgID string
	Body          string
	ReceivedAt    time.Time
}

// Adapter is pluggable messaging (fake, Baileys QR, Cloud API).
type Adapter interface {
	// Start begins receiving; handler is invoked per inbound message.
	Start(ctx context.Context, handler func(InboundMessage) error) error
	Send(ctx context.Context, phone, body string) error
	Name() string
}

// FakeAdapter is an in-memory bus for local e2e tests.
type FakeAdapter struct {
	mu       sync.Mutex
	handler  func(InboundMessage) error
	Sent     []SentMessage
	inbox    chan InboundMessage
}

type SentMessage struct {
	Phone string
	Body  string
	At    time.Time
}

func NewFakeAdapter() *FakeAdapter {
	return &FakeAdapter{inbox: make(chan InboundMessage, 64)}
}

func (f *FakeAdapter) Name() string { return "fake" }

func (f *FakeAdapter) Start(ctx context.Context, handler func(InboundMessage) error) error {
	f.mu.Lock()
	f.handler = handler
	f.mu.Unlock()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case msg := <-f.inbox:
			f.mu.Lock()
			h := f.handler
			f.mu.Unlock()
			if h != nil {
				_ = h(msg)
			}
		}
	}
}

func (f *FakeAdapter) Send(ctx context.Context, phone, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Sent = append(f.Sent, SentMessage{Phone: phone, Body: body, At: time.Now().UTC()})
	return nil
}

// Inject simulates a user sending a WhatsApp message.
func (f *FakeAdapter) Inject(msg InboundMessage) {
	if msg.ReceivedAt.IsZero() {
		msg.ReceivedAt = time.Now().UTC()
	}
	f.inbox <- msg
}

func (f *FakeAdapter) SentTo(phone string) []SentMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []SentMessage
	for _, s := range f.Sent {
		if s.Phone == phone {
			out = append(out, s)
		}
	}
	return out
}
