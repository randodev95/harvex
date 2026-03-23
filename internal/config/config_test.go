package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadUsesSetupFileFallback(t *testing.T) {
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "config.yaml")
	content := `
version: 1
database:
  raw_db_type: postgres
  postgres:
    host: 127.0.0.1
    port: 5432
    name: indexer
    user: postgres
    password_env: POSTGRES_PASSWORD
    sslmode: require
addresses:
  - address: 0xd8da6bf26964af9d7eed9e03e53415d37aa96045
    chain_id: 8453
    fetch_logs: true
    fetch_txns: true
    fetch_token_transfer: true
    contract_name: Sample
    project_name: Demo
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("RPC_INDEXER_CONFIG", cfgPath)
	t.Setenv("RPC_URL", "https://ethereum-rpc.publicnode.com")
	t.Setenv("POSTGRES_DSN", "")
	t.Setenv("POSTGRES_PASSWORD", "postgres")

	got, err := Load("worker")
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if got.ChainID != 8453 {
		t.Fatalf("expected chain id from file, got %d", got.ChainID)
	}
	if got.PostgresDSN == "" {
		t.Fatalf("expected postgres dsn fallback from setup file")
	}
	if got.JobConsumer == "" {
		t.Fatalf("expected worker consumer to be set")
	}
}

func TestLoadRequiresRPCURL(t *testing.T) {
	t.Setenv("RPC_URL", "")
	t.Setenv("POSTGRES_DSN", "host=127.0.0.1 port=5432 dbname=indexer user=postgres password=postgres sslmode=disable")

	_, err := Load("coordinator")
	if err == nil {
		t.Fatalf("expected error when RPC_URL is empty")
	}
}

func TestLoadRejectsInsecureRPCByDefault(t *testing.T) {
	t.Setenv("RPC_URL", "http://insecure-rpc.local")
	t.Setenv("POSTGRES_DSN", "postgres://user:pass@127.0.0.1:5432/db?sslmode=disable")
	_, err := Load("coordinator")
	if err == nil {
		t.Fatalf("expected insecure rpc rejection")
	}
}

func TestLoadAllowsInsecureRPCWithOverride(t *testing.T) {
	t.Setenv("RPC_URL", "http://insecure-rpc.local")
	t.Setenv("ALLOW_INSECURE_RPC", "true")
	t.Setenv("POSTGRES_DSN", "postgres://user:pass@127.0.0.1:5432/db?sslmode=disable")
	cfg, err := Load("coordinator")
	if err != nil {
		t.Fatalf("expected insecure rpc to be allowed with override: %v", err)
	}
	if cfg.RPCURL == "" {
		t.Fatalf("expected rpc url")
	}
}

func TestLoadValidatesQueueAndWorkerParallelismSettings(t *testing.T) {
	t.Setenv("RPC_URL", "https://example-rpc.local")
	t.Setenv("POSTGRES_DSN", "postgres://user:pass@127.0.0.1:5432/db?sslmode=disable")
	t.Setenv("WORKER_JOB_CONCURRENCY", "0")
	_, err := Load("worker")
	if err == nil {
		t.Fatalf("expected validation error for WORKER_JOB_CONCURRENCY")
	}
}
