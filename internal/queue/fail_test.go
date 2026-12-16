package queue

import (
	"context"
	"testing"
	"time"
)

func TestMemoryCancelAndRequeue(t *testing.T) {
	q := NewMemoryLane(20 * time.Millisecond)
	ctx := context.Background()
	_, _ = q.Enqueue(ctx, Inbound{UserID: "u1", Body: "one"})
	job, err := q.Claim(ctx, "w1")
	if err != nil {
		t.Fatal(err)
	}
	if err := q.Cancel(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	ok, err := q.IsCancelled(ctx, job.ID)
	if err != nil || !ok {
		t.Fatalf("cancelled=%v err=%v", ok, err)
	}
	if err := q.RequeueMessages(ctx, "u1", []Inbound{{UserID: "u1", Body: "next"}}); err != nil {
		t.Fatal(err)
	}
	_ = q.Complete(ctx, job.ID)
}
