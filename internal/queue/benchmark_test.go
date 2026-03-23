package queue

import (
	"context"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func BenchmarkEnqueueDequeueAck(b *testing.B) {
	mr, err := miniredis.Run()
	if err != nil {
		b.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	ctx := context.Background()
	q := New(rdb, "bench:jobs", "bench:feedback", "bench:workers", 3)
	if err := q.EnsureGroup(ctx); err != nil {
		b.Fatal(err)
	}
	q.SetReadWindows(64, 64)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		job := RangeJob{
			ChainID:      1,
			From:         uint64(i + 1),
			To:           uint64(i + 2),
			ChunkVersion: 1,
		}
		if err := q.Enqueue(ctx, job); err != nil {
			b.Fatal(err)
		}
		msgs, err := q.Dequeue(ctx, "bench-consumer", 5*time.Millisecond)
		if err != nil {
			b.Fatal(err)
		}
		if len(msgs) == 0 {
			b.Fatal("expected one message")
		}
		if err := q.Ack(ctx, msgs[0].StreamID); err != nil {
			b.Fatal(err)
		}
	}
}
