package queue

import (
	"context"
	"time"
)

// Inbound is a user message waiting to be processed (possibly batched).
type Inbound struct {
	UserID        string    `json:"user_id"`
	Phone         string    `json:"phone"`
	ProviderMsgID string    `json:"provider_msg_id"`
	Body          string    `json:"body"`
	ReceivedAt    time.Time `json:"received_at"`
	CancelJob     bool      `json:"cancel_job,omitempty"`
}

// Job is a debounced work unit for one user lane.
type Job struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Messages  []Inbound `json:"messages"`
	CreatedAt time.Time `json:"created_at"`
	Attempts  int       `json:"attempts"`
}

// Lane is the per-user queue contract.
type Lane interface {
	Enqueue(ctx context.Context, msg Inbound) (jobID string, err error)
	Inject(ctx context.Context, userID string, msg Inbound) error
	Cancel(ctx context.Context, userID string) error
	Claim(ctx context.Context, workerID string) (Job, error)
	Complete(ctx context.Context, jobID string) error
	// Fail requeues with backoff or dead-letters after max attempts.
	Fail(ctx context.Context, jobID string, reason string) error
	RunningInject(ctx context.Context, jobID string) (<-chan Inbound, error)
	IsCancelled(ctx context.Context, jobID string) (bool, error)
	// Heartbeat refreshes the running-lane TTL.
	Heartbeat(ctx context.Context, jobID string) error
	// RequeueMessages enqueues leftover mid-run messages as the next job.
	RequeueMessages(ctx context.Context, userID string, msgs []Inbound) error
}
