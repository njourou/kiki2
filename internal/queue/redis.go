package queue

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	defaultMaxAttempts = 3
	runningTTL         = 90 * time.Second
)

// RedisLane implements Lane with Redis DB keys under Prefix.
type RedisLane struct {
	RDB         *redis.Client
	Prefix      string
	Debounce    time.Duration
	MaxAttempts int
}

func NewRedisLane(rdb *redis.Client, prefix string, debounce time.Duration) *RedisLane {
	if debounce <= 0 {
		debounce = 2 * time.Second
	}
	if prefix == "" {
		prefix = "kiki2:"
	}
	return &RedisLane{RDB: rdb, Prefix: prefix, Debounce: debounce, MaxAttempts: defaultMaxAttempts}
}

func (r *RedisLane) key(parts ...string) string {
	out := r.Prefix
	for i, p := range parts {
		if i > 0 {
			out += ":"
		}
		out += p
	}
	return out
}

func newJobID(userID string) string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s-%d-%s", userID, time.Now().UnixMilli(), hex.EncodeToString(b[:]))
}

func (r *RedisLane) Enqueue(ctx context.Context, msg Inbound) (string, error) {
	if msg.UserID == "" {
		return "", fmt.Errorf("queue: user id required")
	}
	if msg.ReceivedAt.IsZero() {
		msg.ReceivedAt = time.Now().UTC()
	}

	running, err := r.RDB.Get(ctx, r.key("running", msg.UserID)).Result()
	if err == nil && running != "" {
		if msg.CancelJob {
			_ = r.RDB.Set(ctx, r.key("cancel", running), "1", 24*time.Hour).Err()
		}
		b, _ := json.Marshal(msg)
		_ = r.RDB.RPush(ctx, r.key("inject", running), b).Err()
		return running, nil
	}

	b, err := json.Marshal(msg)
	if err != nil {
		return "", err
	}
	bufKey := r.key("lane", msg.UserID, "buf")
	timerKey := r.key("lane", msg.UserID, "timer")
	if err := r.RDB.RPush(ctx, bufKey, b).Err(); err != nil {
		return "", err
	}
	deadline := time.Now().Add(r.Debounce).UnixMilli()
	if err := r.RDB.Set(ctx, timerKey, deadline, r.Debounce+2*time.Minute).Err(); err != nil {
		return "", err
	}
	jobID := newJobID(msg.UserID)
	_ = r.RDB.Set(ctx, r.key("lane", msg.UserID, "job"), jobID, r.Debounce+2*time.Minute).Err()
	// Durable due set — survives gateway restart (FlusherLoop drains it).
	_ = r.RDB.ZAdd(ctx, r.key("debounce"), redis.Z{Score: float64(deadline), Member: msg.UserID}).Err()
	return jobID, nil
}

// FlusherLoop periodically promotes due debounce buffers. Run from gateway.
func (r *RedisLane) FlusherLoop(ctx context.Context) {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			_ = r.flushDue(ctx)
		}
	}
}

func (r *RedisLane) flushDue(ctx context.Context) error {
	now := float64(time.Now().UnixMilli())
	users, err := r.RDB.ZRangeByScore(ctx, r.key("debounce"), &redis.ZRangeBy{
		Min: "-inf", Max: strconv.FormatInt(int64(now), 10),
	}).Result()
	if err != nil {
		return err
	}
	for _, userID := range users {
		score, err := r.RDB.ZScore(ctx, r.key("debounce"), userID).Result()
		if err != nil {
			continue
		}
		_ = r.flush(ctx, userID, int64(score))
	}
	return nil
}

func (r *RedisLane) flush(ctx context.Context, userID string, expectedDeadline int64) error {
	timerKey := r.key("lane", userID, "timer")
	cur, err := r.RDB.Get(ctx, timerKey).Int64()
	if err == redis.Nil {
		_ = r.RDB.ZRem(ctx, r.key("debounce"), userID).Err()
		return nil
	}
	if err != nil {
		return err
	}
	if cur != expectedDeadline {
		// debounce extended — update zset score already done on enqueue
		return nil
	}
	bufKey := r.key("lane", userID, "buf")
	jobKey := r.key("lane", userID, "job")
	jobID, _ := r.RDB.Get(ctx, jobKey).Result()
	raw, err := r.RDB.LRange(ctx, bufKey, 0, -1).Result()
	if err != nil {
		return err
	}
	_ = r.RDB.Del(ctx, bufKey, timerKey, jobKey).Err()
	_ = r.RDB.ZRem(ctx, r.key("debounce"), userID).Err()
	if len(raw) == 0 {
		return nil
	}
	if jobID == "" {
		jobID = newJobID(userID)
	}
	msgs := make([]Inbound, 0, len(raw))
	for _, s := range raw {
		var m Inbound
		if json.Unmarshal([]byte(s), &m) == nil {
			msgs = append(msgs, m)
		}
	}
	job := Job{ID: jobID, UserID: userID, Messages: msgs, CreatedAt: time.Now().UTC(), Attempts: 0}
	return r.pushReady(ctx, job)
}

func (r *RedisLane) pushReady(ctx context.Context, job Job) error {
	b, err := json.Marshal(job)
	if err != nil {
		return err
	}
	_ = r.RDB.Set(ctx, r.key("jobmeta", job.ID), b, 24*time.Hour).Err()
	return r.RDB.RPush(ctx, r.key("ready"), b).Err()
}

func (r *RedisLane) Inject(ctx context.Context, userID string, msg Inbound) error {
	msg.UserID = userID
	_, err := r.Enqueue(ctx, msg)
	return err
}

func (r *RedisLane) Cancel(ctx context.Context, userID string) error {
	jobID, err := r.RDB.Get(ctx, r.key("running", userID)).Result()
	if err == redis.Nil {
		return nil
	}
	if err != nil {
		return err
	}
	return r.RDB.Set(ctx, r.key("cancel", jobID), "1", 24*time.Hour).Err()
}

func (r *RedisLane) IsCancelled(ctx context.Context, jobID string) (bool, error) {
	n, err := r.RDB.Exists(ctx, r.key("cancel", jobID)).Result()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *RedisLane) Claim(ctx context.Context, workerID string) (Job, error) {
	for {
		res, err := r.RDB.BLPop(ctx, 5*time.Second, r.key("ready")).Result()
		if err == redis.Nil {
			continue
		}
		if err != nil {
			return Job{}, err
		}
		if len(res) < 2 {
			continue
		}
		var job Job
		if err := json.Unmarshal([]byte(res[1]), &job); err != nil {
			continue
		}
		ok, err := r.RDB.SetNX(ctx, r.key("running", job.UserID), job.ID, runningTTL).Result()
		if err != nil {
			return Job{}, err
		}
		if !ok {
			_ = r.RDB.RPush(ctx, r.key("ready"), res[1]).Err()
			time.Sleep(50 * time.Millisecond)
			continue
		}
		_ = r.RDB.Set(ctx, r.key("jobuser", job.ID), job.UserID, 24*time.Hour).Err()
		_ = r.RDB.Set(ctx, r.key("jobmeta", job.ID), res[1], 24*time.Hour).Err()
		_ = r.RDB.Set(ctx, r.key("jobworker", job.ID), workerID, runningTTL).Err()
		return job, nil
	}
}

func (r *RedisLane) Heartbeat(ctx context.Context, jobID string) error {
	userID, err := r.RDB.Get(ctx, r.key("jobuser", jobID)).Result()
	if err != nil {
		return err
	}
	_ = r.RDB.Expire(ctx, r.key("running", userID), runningTTL).Err()
	_ = r.RDB.Expire(ctx, r.key("jobworker", jobID), runningTTL).Err()
	return nil
}

func (r *RedisLane) Complete(ctx context.Context, jobID string) error {
	userID, _ := r.RDB.Get(ctx, r.key("jobuser", jobID)).Result()
	// Preserve unprocessed inject as next job instead of dropping.
	raw, _ := r.RDB.LRange(ctx, r.key("inject", jobID), 0, -1).Result()
	_ = r.RDB.Del(ctx, r.key("inject", jobID), r.key("cancel", jobID), r.key("jobuser", jobID), r.key("jobworker", jobID)).Err()
	if userID != "" {
		_ = r.RDB.Del(ctx, r.key("running", userID)).Err()
	}
	if len(raw) > 0 && userID != "" {
		msgs := make([]Inbound, 0, len(raw))
		for _, s := range raw {
			var m Inbound
			if json.Unmarshal([]byte(s), &m) == nil {
				msgs = append(msgs, m)
			}
		}
		if len(msgs) > 0 {
			_ = r.RequeueMessages(ctx, userID, msgs)
		}
	}
	return nil
}

func (r *RedisLane) RequeueMessages(ctx context.Context, userID string, msgs []Inbound) error {
	if len(msgs) == 0 {
		return nil
	}
	job := Job{
		ID:        newJobID(userID),
		UserID:    userID,
		Messages:  msgs,
		CreatedAt: time.Now().UTC(),
		Attempts:  0,
	}
	return r.pushReady(ctx, job)
}

func (r *RedisLane) Fail(ctx context.Context, jobID, reason string) error {
	userID, _ := r.RDB.Get(ctx, r.key("jobuser", jobID)).Result()
	metaRaw, err := r.RDB.Get(ctx, r.key("jobmeta", jobID)).Result()
	var job Job
	if err == nil {
		_ = json.Unmarshal([]byte(metaRaw), &job)
	}
	if job.ID == "" {
		job.ID = jobID
		job.UserID = userID
	}
	job.Attempts++
	max := r.MaxAttempts
	if max <= 0 {
		max = defaultMaxAttempts
	}

	// Unlock lane before requeue/dead.
	if userID != "" {
		_ = r.RDB.Del(ctx, r.key("running", userID)).Err()
	}
	_ = r.RDB.Del(ctx, r.key("cancel", jobID), r.key("jobworker", jobID)).Err()

	rec := map[string]any{
		"job_id":     job.ID,
		"user_id":    job.UserID,
		"attempts":   job.Attempts,
		"last_error": reason,
		"at":         time.Now().UTC(),
		"messages":   job.Messages,
	}
	rb, _ := json.Marshal(rec)

	if job.Attempts >= max {
		_ = r.RDB.RPush(ctx, r.key("dead"), rb).Err()
		_ = r.RDB.Del(ctx, r.key("inject", jobID), r.key("jobuser", jobID), r.key("jobmeta", jobID)).Err()
		return nil
	}

	// Preserve inject into the retry job messages.
	raw, _ := r.RDB.LRange(ctx, r.key("inject", jobID), 0, -1).Result()
	for _, s := range raw {
		var m Inbound
		if json.Unmarshal([]byte(s), &m) == nil {
			job.Messages = append(job.Messages, m)
		}
	}
	_ = r.RDB.Del(ctx, r.key("inject", jobID)).Err()

	delay := time.Duration(job.Attempts) * time.Second
	job.ID = newJobID(job.UserID)
	b, _ := json.Marshal(job)
	_ = r.RDB.Set(ctx, r.key("jobmeta", job.ID), b, 24*time.Hour).Err()
	// delayed requeue
	go func() {
		time.Sleep(delay)
		ctx2, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = r.RDB.RPush(ctx2, r.key("ready"), b).Err()
	}()
	_ = r.RDB.Del(ctx, r.key("jobuser", jobID)).Err()
	return nil
}

func (r *RedisLane) RunningInject(ctx context.Context, jobID string) (<-chan Inbound, error) {
	ch := make(chan Inbound, 16)
	go func() {
		defer close(ch)
		key := r.key("inject", jobID)
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			res, err := r.RDB.BLPop(ctx, time.Second, key).Result()
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				continue
			}
			if len(res) < 2 {
				continue
			}
			var msg Inbound
			if json.Unmarshal([]byte(res[1]), &msg) == nil {
				select {
				case ch <- msg:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return ch, nil
}
