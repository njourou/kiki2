package queue

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// MemoryLane is an in-process Lane for tests and local smoke runs.
type MemoryLane struct {
	Debounce time.Duration

	mu        sync.Mutex
	pending   map[string]*pendingBuf // userID -> debounce buffer
	ready     chan Job
	running   map[string]string      // userID -> jobID
	inject    map[string]chan Inbound // jobID -> inject ch
	cancel    map[string]chan struct{}
	completed map[string]bool
}

type pendingBuf struct {
	jobID    string
	msgs     []Inbound
	timer    *time.Timer
	deadline time.Time
}

func NewMemoryLane(debounce time.Duration) *MemoryLane {
	if debounce <= 0 {
		debounce = 2 * time.Second
	}
	return &MemoryLane{
		Debounce:  debounce,
		pending:   map[string]*pendingBuf{},
		ready:     make(chan Job, 64),
		running:   map[string]string{},
		inject:    map[string]chan Inbound{},
		cancel:    map[string]chan struct{}{},
		completed: map[string]bool{},
	}
}

func (m *MemoryLane) Enqueue(ctx context.Context, msg Inbound) (string, error) {
	if msg.UserID == "" {
		return "", fmt.Errorf("queue: user id required")
	}
	if msg.ReceivedAt.IsZero() {
		msg.ReceivedAt = time.Now().UTC()
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if jobID, ok := m.running[msg.UserID]; ok {
		if msg.CancelJob {
			if ch, ok := m.cancel[jobID]; ok {
				select {
				case <-ch:
				default:
					close(ch)
				}
			}
		}
		if ch, ok := m.inject[jobID]; ok {
			select {
			case ch <- msg:
			default:
				// drop if inject buffer full; worker still has original batch
			}
		}
		return jobID, nil
	}

	buf, ok := m.pending[msg.UserID]
	if !ok {
		buf = &pendingBuf{jobID: newID(), msgs: nil}
		m.pending[msg.UserID] = buf
		d := m.Debounce
		uid := msg.UserID
		buf.timer = time.AfterFunc(d, func() { m.flush(uid) })
	} else {
		buf.timer.Stop()
		buf.timer = time.AfterFunc(m.Debounce, func() { m.flush(msg.UserID) })
	}
	buf.msgs = append(buf.msgs, msg)
	return buf.jobID, nil
}

func (m *MemoryLane) flush(userID string) {
	m.mu.Lock()
	buf, ok := m.pending[userID]
	if !ok {
		m.mu.Unlock()
		return
	}
	delete(m.pending, userID)
	job := Job{
		ID:        buf.jobID,
		UserID:    userID,
		Messages:  append([]Inbound(nil), buf.msgs...),
		CreatedAt: time.Now().UTC(),
	}
	m.inject[job.ID] = make(chan Inbound, 16)
	m.cancel[job.ID] = make(chan struct{})
	m.mu.Unlock()

	select {
	case m.ready <- job:
	default:
		// bounded: best-effort; tests use small loads
		go func() { m.ready <- job }()
	}
}

func (m *MemoryLane) Inject(ctx context.Context, userID string, msg Inbound) error {
	msg.UserID = userID
	_, err := m.Enqueue(ctx, msg)
	return err
}

func (m *MemoryLane) Cancel(ctx context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	jobID, ok := m.running[userID]
	if !ok {
		return nil
	}
	if ch, ok := m.cancel[jobID]; ok {
		select {
		case <-ch:
		default:
			close(ch)
		}
	}
	return nil
}

func (m *MemoryLane) Claim(ctx context.Context, workerID string) (Job, error) {
	select {
	case <-ctx.Done():
		return Job{}, ctx.Err()
	case job := <-m.ready:
		m.mu.Lock()
		m.running[job.UserID] = job.ID
		m.mu.Unlock()
		return job, nil
	}
}

func (m *MemoryLane) Complete(ctx context.Context, jobID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for uid, id := range m.running {
		if id == jobID {
			delete(m.running, uid)
		}
	}
	if ch, ok := m.inject[jobID]; ok {
		close(ch)
		delete(m.inject, jobID)
	}
	delete(m.cancel, jobID)
	m.completed[jobID] = true
	return nil
}

func (m *MemoryLane) Fail(ctx context.Context, jobID, reason string) error {
	return m.Complete(ctx, jobID)
}

func (m *MemoryLane) RunningInject(ctx context.Context, jobID string) (<-chan Inbound, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch, ok := m.inject[jobID]
	if !ok {
		return nil, fmt.Errorf("queue: unknown job %s", jobID)
	}
	return ch, nil
}

func (m *MemoryLane) IsCancelled(ctx context.Context, jobID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch, ok := m.cancel[jobID]
	if !ok {
		return false, nil
	}
	select {
	case <-ch:
		return true, nil
	default:
		return false, nil
	}
}

func (m *MemoryLane) Heartbeat(context.Context, string) error { return nil }

func (m *MemoryLane) RequeueMessages(ctx context.Context, userID string, msgs []Inbound) error {
	for _, msg := range msgs {
		msg.UserID = userID
		if _, err := m.Enqueue(ctx, msg); err != nil {
			return err
		}
	}
	return nil
}
