//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	redisclient "github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	rediscontainer "github.com/testcontainers/testcontainers-go/modules/redis"
	"github.com/testcontainers/testcontainers-go/wait"

	"rpc-indexer/internal/coordinator"
	"rpc-indexer/internal/metrics"
	"rpc-indexer/internal/queue"
	"rpc-indexer/internal/rpc"
	"rpc-indexer/internal/store"
	"rpc-indexer/internal/worker"
)

func TestCheckpointDrivenPipeline(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Skipf("docker provider unavailable: %v", r)
		}
	}()

	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	rpcServer := newFakeRPCServer(10)
	defer rpcServer.Close()

	pgC, err := postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase("indexer"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections")),
	)
	if err != nil {
		t.Skipf("postgres container unavailable: %v", err)
	}
	defer func() { _ = pgC.Terminate(ctx) }()
	pgDSN, err := pgC.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}

	redisC, err := rediscontainer.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Skipf("redis container unavailable: %v", err)
	}
	defer func() { _ = redisC.Terminate(ctx) }()
	redisAddr, err := redisC.ConnectionString(ctx)
	if err != nil {
		t.Fatal(err)
	}
	redisAddr = strings.TrimPrefix(redisAddr, "redis://")

	st, err := store.New(ctx, pgDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureCheckpoint(ctx, 1); err != nil {
		t.Fatal(err)
	}

	rdb := redisclient.NewClient(&redisclient.Options{Addr: redisAddr})
	defer rdb.Close()
	q := queue.New(rdb, "indexer:jobs", "indexer:feedback", "indexer-workers", 3)
	if err := q.EnsureGroup(ctx); err != nil {
		t.Fatal(err)
	}

	met := metrics.New()
	client := rpc.NewEVMClient(rpcServer.URL)
	coord := coordinator.New(1, 20*time.Millisecond, 2, 5, 3, logger, st, q, client, met)
	w := worker.New(1, "itest-worker", logger, q, st, client, met)

	runCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_ = coord.Run(runCtx)
	}()
	go func() {
		defer wg.Done()
		_ = w.Run(runCtx)
	}()
	wg.Wait()

	indexed, safeObserved, err := st.Checkpoint(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if indexed == 0 {
		t.Fatalf("expected indexed checkpoint to advance, got %d", indexed)
	}
	if safeObserved == 0 {
		t.Fatalf("expected safe head observed to be tracked, got %d", safeObserved)
	}
}

func newFakeRPCServer(safeHead uint64) *httptest.Server {
	type reqBody struct {
		Method string            `json:"method"`
		Params []json.RawMessage `json:"params"`
	}
	handler := func(w http.ResponseWriter, r *http.Request) {
		var req reqBody
		_ = json.NewDecoder(r.Body).Decode(&req)

		switch req.Method {
		case "eth_getBlockByNumber":
			var tag string
			_ = json.Unmarshal(req.Params[0], &tag)
			num := uint64(0)
			if tag == "safe" || tag == "latest" {
				num = safeHead
			} else {
				num = mustHexToUint(strings.TrimPrefix(tag, "0x"))
			}
			block := map[string]any{
				"number":     fmt.Sprintf("0x%x", num),
				"hash":       fmt.Sprintf("0x%064x", num+1000),
				"parentHash": fmt.Sprintf("0x%064x", num+999),
				"timestamp":  fmt.Sprintf("0x%x", 1700000000+num),
			}
			if num == 0 {
				block["parentHash"] = fmt.Sprintf("0x%064x", 0)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      1,
				"result":  block,
			})
		default:
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      1,
				"error": map[string]any{
					"code":    -32000,
					"message": "unsupported",
				},
			})
		}
	}
	return httptest.NewServer(http.HandlerFunc(handler))
}

func mustHexToUint(v string) uint64 {
	var n uint64
	for _, c := range v {
		n *= 16
		switch {
		case c >= '0' && c <= '9':
			n += uint64(c - '0')
		case c >= 'a' && c <= 'f':
			n += uint64(c-'a') + 10
		case c >= 'A' && c <= 'F':
			n += uint64(c-'A') + 10
		}
	}
	return n
}
