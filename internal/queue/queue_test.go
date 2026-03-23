package queue

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestQueueEnqueueDedupAndDequeue(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	ctx := context.Background()
	q := New(rdb, "jobs", "feedback", "workers", 2)
	if err := q.EnsureGroup(ctx); err != nil {
		t.Fatal(err)
	}

	job := RangeJob{ChainID: 1, From: 10, To: 20, ChunkVersion: 1}
	if err := q.Enqueue(ctx, job); err != nil {
		t.Fatal(err)
	}
	if err := q.Enqueue(ctx, job); err != nil {
		t.Fatal(err)
	}

	res, err := q.Dequeue(ctx, "c1", 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 {
		t.Fatalf("expected exactly one message after dedup, got %d", len(res))
	}
	if res[0].Job.From != 10 || res[0].Job.To != 20 {
		t.Fatalf("unexpected range: %+v", res[0].Job)
	}
}

func TestQueueNackToDLQ(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	ctx := context.Background()

	q := New(rdb, "jobs", "feedback", "workers", 0)
	if err := q.EnsureGroup(ctx); err != nil {
		t.Fatal(err)
	}
	job := RangeJob{ChainID: 1, From: 1, To: 1, ChunkVersion: 1}
	raw, _ := json.Marshal(job)
	id := rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: "jobs",
		Values: map[string]any{"job": string(raw)},
	}).Val()
	msgs, err := q.Dequeue(ctx, "c1", 10*time.Millisecond)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("dequeue failed: len=%d err=%v", len(msgs), err)
	}

	if err := q.NackOrDLQ(ctx, ReceivedJob{StreamID: id, Job: msgs[0].Job}, "boom"); err != nil {
		t.Fatal(err)
	}
	dlq := rdb.XRange(ctx, "jobs:dlq", "-", "+").Val()
	if len(dlq) != 1 {
		t.Fatalf("expected one dlq message, got %d", len(dlq))
	}
}

func TestQueueRetryBypassesDedup(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	ctx := context.Background()

	q := New(rdb, "jobs", "feedback", "workers", 2)
	if err := q.EnsureGroup(ctx); err != nil {
		t.Fatal(err)
	}
	job := RangeJob{ChainID: 1, From: 7, To: 9, ChunkVersion: 1}
	if err := q.Enqueue(ctx, job); err != nil {
		t.Fatal(err)
	}
	msgs, err := q.Dequeue(ctx, "c1", 10*time.Millisecond)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("dequeue failed: len=%d err=%v", len(msgs), err)
	}
	if err := q.NackOrDLQ(ctx, msgs[0], "transient"); err != nil {
		t.Fatal(err)
	}
	msgs2, err := q.Dequeue(ctx, "c1", 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs2) != 1 {
		t.Fatalf("expected retry message to be re-enqueued, got %d", len(msgs2))
	}
	if msgs2[0].Job.Retries != 1 {
		t.Fatalf("expected retries=1, got %+v", msgs2[0].Job)
	}
}

func TestQueueClaimPending(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	ctx := context.Background()

	q := New(rdb, "jobs", "feedback", "workers", 2)
	if err := q.EnsureGroup(ctx); err != nil {
		t.Fatal(err)
	}
	job := RangeJob{ChainID: 1, From: 1, To: 1, ChunkVersion: 1}
	if err := q.Enqueue(ctx, job); err != nil {
		t.Fatal(err)
	}
	msgs, err := q.Dequeue(ctx, "c1", 10*time.Millisecond)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("dequeue failed: len=%d err=%v", len(msgs), err)
	}
	claimed, err := q.ClaimPending(ctx, "c2", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(claimed) != 1 {
		t.Fatalf("expected one claimed pending message, got %d", len(claimed))
	}
}

func TestQueueHighestPlannedTo(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	ctx := context.Background()

	q := New(rdb, "jobs", "feedback", "workers", 2)
	if err := q.EnsureGroup(ctx); err != nil {
		t.Fatal(err)
	}
	_ = q.Enqueue(ctx, RangeJob{ChainID: 1, From: 1, To: 5, ChunkVersion: 1})
	_ = q.Enqueue(ctx, RangeJob{ChainID: 1, From: 6, To: 20, ChunkVersion: 1})
	_ = q.Enqueue(ctx, RangeJob{ChainID: 10, From: 1, To: 100, ChunkVersion: 1})

	maxTo, found, err := q.HighestPlannedTo(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatalf("expected found=true")
	}
	if maxTo != 20 {
		t.Fatalf("expected maxTo=20, got %d", maxTo)
	}
}
