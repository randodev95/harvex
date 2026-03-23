package queue

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type RangeJob struct {
	ChainID      int64  `json:"chain_id"`
	From         uint64 `json:"from"`
	To           uint64 `json:"to"`
	ChunkVersion int    `json:"chunk_version"`
	Retries      int    `json:"retries"`
}

type ReceivedJob struct {
	StreamID string
	Job      RangeJob
}

type Queue struct {
	client         *redis.Client
	stream         string
	feedbackStream string
	group          string
	maxJobRetries  int
	dequeueCount   int64
	claimCount     int64
}

func New(client *redis.Client, stream, feedbackStream, group string, maxJobRetries int) *Queue {
	return &Queue{
		client:         client,
		stream:         stream,
		feedbackStream: feedbackStream,
		group:          group,
		maxJobRetries:  maxJobRetries,
		dequeueCount:   16,
		claimCount:     16,
	}
}

func (q *Queue) SetReadWindows(dequeueCount, claimCount int64) {
	if dequeueCount > 0 {
		q.dequeueCount = dequeueCount
	}
	if claimCount > 0 {
		q.claimCount = claimCount
	}
}

func (q *Queue) EnsureGroup(ctx context.Context) error {
	err := q.client.XGroupCreateMkStream(ctx, q.stream, q.group, "0").Err()
	if err != nil && err.Error() != "BUSYGROUP Consumer Group name already exists" {
		return err
	}
	return nil
}

func (q *Queue) Enqueue(ctx context.Context, job RangeJob) error {
	_, err := q.enqueue(ctx, job, true)
	return err
}

func (q *Queue) enqueue(ctx context.Context, job RangeJob, useDedup bool) (bool, error) {
	if useDedup {
		key := q.dedupKey(job)
		added, err := q.client.SetNX(ctx, key, "1", 30*time.Minute).Result()
		if err != nil {
			return false, err
		}
		if !added {
			return false, nil
		}
	}
	payload, err := json.Marshal(job)
	if err != nil {
		return false, err
	}
	err = q.client.XAdd(ctx, &redis.XAddArgs{
		Stream: q.stream,
		ID:     "*",
		Values: map[string]any{"job": string(payload)},
	}).Err()
	if err != nil {
		return false, err
	}
	return true, nil
}

func (q *Queue) EnqueueRetry(ctx context.Context, job RangeJob) error {
	_, err := q.enqueue(ctx, job, false)
	return err
}

func (q *Queue) EnqueueOutcome(ctx context.Context, job RangeJob) (bool, error) {
	return q.enqueue(ctx, job, true)
}

func (q *Queue) EnqueueRetryOutcome(ctx context.Context, job RangeJob) (bool, error) {
	return q.enqueue(ctx, job, false)
}

func (q *Queue) ReadFeedback(ctx context.Context, lastID string, block time.Duration) (kind string, nextID string, err error) {
	if lastID == "" {
		lastID = "$"
	}
	res, err := q.client.XRead(ctx, &redis.XReadArgs{
		Streams: []string{q.feedbackStream, lastID},
		Count:   1,
		Block:   block,
	}).Result()
	if err == redis.Nil || len(res) == 0 || len(res[0].Messages) == 0 {
		return "", lastID, nil
	}
	if err != nil {
		return "", lastID, err
	}
	msg := res[0].Messages[0]
	if kind, ok := msg.Values["kind"].(string); ok {
		return kind, msg.ID, nil
	}
	return "", msg.ID, nil
}

func (q *Queue) Dequeue(ctx context.Context, consumer string, block time.Duration) ([]ReceivedJob, error) {
	results, err := q.client.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    q.group,
		Consumer: consumer,
		Streams:  []string{q.stream, ">"},
		Count:    q.dequeueCount,
		Block:    block,
	}).Result()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]ReceivedJob, 0, len(results))
	for _, stream := range results {
		for _, msg := range stream.Messages {
			raw, ok := msg.Values["job"].(string)
			if !ok {
				continue
			}
			var job RangeJob
			if err := json.Unmarshal([]byte(raw), &job); err != nil {
				_ = q.SendToDLQ(ctx, msg.ID, raw, fmt.Sprintf("bad payload: %v", err))
				_ = q.Ack(ctx, msg.ID)
				continue
			}
			out = append(out, ReceivedJob{StreamID: msg.ID, Job: job})
		}
	}
	return out, nil
}

func (q *Queue) Ack(ctx context.Context, streamID string) error {
	return q.client.XAck(ctx, q.stream, q.group, streamID).Err()
}

func (q *Queue) NackOrDLQ(ctx context.Context, received ReceivedJob, reason string) error {
	job := received.Job
	job.Retries++
	if job.Retries > q.maxJobRetries {
		raw, _ := json.Marshal(job)
		if err := q.SendToDLQ(ctx, received.StreamID, string(raw), reason); err != nil {
			return err
		}
		return q.Ack(ctx, received.StreamID)
	}

	if err := q.EnqueueRetry(ctx, job); err != nil {
		return err
	}
	return q.Ack(ctx, received.StreamID)
}

func (q *Queue) ClaimPending(ctx context.Context, consumer string, minIdle time.Duration) ([]ReceivedJob, error) {
	start := "0-0"
	res, _, err := q.client.XAutoClaim(ctx, &redis.XAutoClaimArgs{
		Stream:   q.stream,
		Group:    q.group,
		Consumer: consumer,
		MinIdle:  minIdle,
		Start:    start,
		Count:    q.claimCount,
	}).Result()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]ReceivedJob, 0, len(res))
	for _, msg := range res {
		raw, ok := msg.Values["job"].(string)
		if !ok {
			continue
		}
		var job RangeJob
		if err := json.Unmarshal([]byte(raw), &job); err != nil {
			_ = q.SendToDLQ(ctx, msg.ID, raw, fmt.Sprintf("bad payload: %v", err))
			_ = q.Ack(ctx, msg.ID)
			continue
		}
		out = append(out, ReceivedJob{StreamID: msg.ID, Job: job})
	}
	return out, nil
}

func (q *Queue) HighestPlannedTo(ctx context.Context, chainID int64) (uint64, bool, error) {
	maxTo := uint64(0)
	found := false
	records, err := q.client.XRange(ctx, q.stream, "-", "+").Result()
	if err != nil {
		return 0, false, err
	}
	for _, msg := range records {
		raw, ok := msg.Values["job"].(string)
		if !ok {
			continue
		}
		var job RangeJob
		if err := json.Unmarshal([]byte(raw), &job); err != nil {
			continue
		}
		if job.ChainID != chainID {
			continue
		}
		if !found || job.To > maxTo {
			maxTo = job.To
			found = true
		}
	}
	return maxTo, found, nil
}

func (q *Queue) SendToDLQ(ctx context.Context, originalID, raw, reason string) error {
	return q.client.XAdd(ctx, &redis.XAddArgs{
		Stream: q.stream + ":dlq",
		ID:     "*",
		Values: map[string]any{
			"original_id": originalID,
			"payload":     raw,
			"reason":      reason,
		},
	}).Err()
}

func (q *Queue) EmitFeedback(ctx context.Context, kind string) error {
	return q.client.XAdd(ctx, &redis.XAddArgs{
		Stream: q.feedbackStream,
		ID:     "*",
		Values: map[string]any{"kind": kind},
	}).Err()
}

func (q *Queue) PendingCount(ctx context.Context) (int64, error) {
	summary, err := q.client.XPending(ctx, q.stream, q.group).Result()
	if err != nil {
		return 0, err
	}
	return summary.Count, nil
}

func (q *Queue) DLQCount(ctx context.Context) (int64, error) {
	return q.client.XLen(ctx, q.stream+":dlq").Result()
}

func (q *Queue) dedupKey(job RangeJob) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%d:%d", job.ChainID, job.From, job.To, job.ChunkVersion)))
	return "indexer:jobdedup:" + hex.EncodeToString(sum[:])
}
