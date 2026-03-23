package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"rpc-indexer/internal/pgembed"
	"rpc-indexer/internal/setup"
	"rpc-indexer/internal/store"
)

func TestUsagePrintsCommands(t *testing.T) {
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	defer func() { os.Stderr = old }()

	usage()
	_ = w.Close()

	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	got := buf.String()
	if !strings.Contains(got, "harvex setup") {
		t.Fatalf("expected usage to include setup command, got: %s", got)
	}
	if !strings.Contains(got, "setup validate") {
		t.Fatalf("expected usage to include validate command, got: %s", got)
	}
	if !strings.Contains(got, "fetch-address") {
		t.Fatalf("expected usage to include fetch-address command, got: %s", got)
	}
}

func TestSyncLatestHeads_UpdatesCheckpointStateForAllChains(t *testing.T) {
	ctx := t.Context()
	t.Setenv("ALLOW_INSECURE_RPC", "true")
	port := uint32(55439)
	embeddedCfg := pgembed.Config{
		DataDir:  filepath.Join(t.TempDir(), "pgdata"),
		Port:     port,
		Database: "indexer",
		Username: "indexer",
		Password: "test-password",
	}
	cleanup, err := pgembed.EnsureRunning(ctx, embeddedCfg)
	if err != nil {
		t.Fatalf("start embedded postgres: %v", err)
	}
	defer cleanup()

	dsn := "postgres://indexer:test-password@127.0.0.1:55439/indexer?sslmode=disable"
	st, err := store.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := st.EnsureCheckpoint(ctx, 1); err != nil {
		t.Fatalf("ensure chain 1 checkpoint: %v", err)
	}
	if err := st.EnsureCheckpoint(ctx, 10); err != nil {
		t.Fatalf("ensure chain 10 checkpoint: %v", err)
	}

	mainnetRPC := mockHeadRPCServer(12345)
	defer mainnetRPC.Close()
	optimismRPC := mockHeadRPCServer(98765)
	defer optimismRPC.Close()

	cfg := setup.FileConfig{
		RPCSources: []setup.ChainRPCSource{
			{ChainID: 1, Primary: []string{mainnetRPC.URL}},
			{ChainID: 10, Primary: []string{optimismRPC.URL}},
		},
	}
	chainIDs := []int64{1, 10}
	var out bytes.Buffer
	updated, err := syncLatestHeads(ctx, st, cfg, &out, chainIDs)
	if err != nil {
		t.Fatalf("sync heads: %v", err)
	}
	if updated != 2 {
		t.Fatalf("expected 2 updated chains, got %d output=%s", updated, out.String())
	}

	_, safe1, err := st.Checkpoint(ctx, 1)
	if err != nil {
		t.Fatalf("checkpoint chain 1: %v", err)
	}
	if safe1 != 12345 {
		t.Fatalf("expected chain 1 safe head 12345, got %d", safe1)
	}
	_, safe10, err := st.Checkpoint(ctx, 10)
	if err != nil {
		t.Fatalf("checkpoint chain 10: %v", err)
	}
	if safe10 != 98765 {
		t.Fatalf("expected chain 10 safe head 98765, got %d", safe10)
	}
}

func mockHeadRPCServer(head uint64) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		resp := map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"result": map[string]any{
				"number": "0x" + strings.TrimLeft(strings.ToLower(strconv.FormatUint(head, 16)), "0"),
			},
		}
		data, _ := json.Marshal(resp)
		_, _ = w.Write(data)
	}))
}
