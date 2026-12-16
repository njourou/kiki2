package queue

import (
	"context"
	"testing"
	"time"
)

func TestDebounceBatches(t *testing.T) {
	q := NewMemoryLane(50 * time.Millisecond)
	ctx := context.Background()
	id1, err := q.Enqueue(ctx, Inbound{UserID: "u1", Body: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	id2, err := q.Enqueue(ctx, Inbound{UserID: "u1", Body: "again"})
	if err != nil {
		t.Fatal(err)
	}
	if id1 != id2 {
		t.Fatalf("expected same job during debounce: %s vs %s", id1, id2)
	}

	claimCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	job, err := q.Claim(claimCtx, "w1")
	if err != nil {
		t.Fatal(err)
	}
	if len(job.Messages) != 2 {
		t.Fatalf("want 2 msgs got %d", len(job.Messages))
	}
	if err := q.Complete(ctx, job.ID); err != nil {
		t.Fatal(err)
	}
}

func TestInjectWhileRunning(t *testing.T) {
	q := NewMemoryLane(20 * time.Millisecond)
	ctx := context.Background()
	_, _ = q.Enqueue(ctx, Inbound{UserID: "u2", Body: "one"})
	job, err := q.Claim(context.Background(), "w1")
	if err != nil {
		t.Fatal(err)
	}
	inj, err := q.RunningInject(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.Enqueue(ctx, Inbound{UserID: "u2", Body: "inject"}); err != nil {
		t.Fatal(err)
	}
	select {
	case msg := <-inj:
		if msg.Body != "inject" {
			t.Fatalf("body=%q", msg.Body)
		}
	case <-time.After(time.Second):
		t.Fatal("timeout waiting inject")
	}
	_ = q.Complete(ctx, job.ID)
}
