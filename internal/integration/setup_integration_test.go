//go:build integration

package integration_test

import (
	"context"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"rpc-indexer/internal/setup"
	"rpc-indexer/internal/store"
)

func TestSetupPersistSyncsToDBAndFile(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Skipf("docker provider unavailable: %v", r)
		}
	}()
	ctx := context.Background()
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

	dsn, err := pgC.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}

	cfg := setup.FileConfig{
		Version: 1,
		Database: setup.DatabaseConfig{
			RawDBType: "postgres",
			Postgres: setup.PostgresConfig{
				Host: "127.0.0.1", Port: 5432, Name: "indexer", User: "postgres", PasswordEnv: "TEST_POSTGRES_PASSWORD", SSLMode: "disable",
			},
		},
		Addresses: []setup.AddressSpec{{
			Address: "0xd8da6bf26964af9d7eed9e03e53415d37aa96045", ChainID: 1,
			FetchLogs: true, FetchTxns: true, FetchTokenTransfer: false,
			ContractName: "Vault", ProjectName: "ProjA",
		}},
	}
	// Use actual container DSN values by loading source from a connected store.
	st, err := store.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	// Rewrite DB section to match container endpoint.
	port, err := pgC.MappedPort(ctx, "5432/tcp")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Postgres = setup.PostgresConfig{
		Host:        "localhost",
		Port:        mustAtoi(t, port.Port()),
		Name:        "indexer",
		User:        "postgres",
		PasswordEnv: "TEST_POSTGRES_PASSWORD",
		SSLMode:     "disable",
	}
	t.Setenv("TEST_POSTGRES_PASSWORD", "postgres")
	t.Setenv("APP_ENV", "dev")

	path := filepath.Join(t.TempDir(), "config.yaml")
	svc := setup.NewService(nil, nil)
	if err := svc.Persist(ctx, path, cfg); err != nil {
		t.Fatal(err)
	}

	loaded, err := setup.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Addresses) != 1 {
		t.Fatalf("expected one address in file, got %d", len(loaded.Addresses))
	}

	dsn2, err := cfg.Database.Postgres.BuildDSN("postgres")
	if err != nil {
		t.Fatal(err)
	}
	st2, err := store.New(ctx, dsn2)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	items, err := st2.ListTrackedAddresses(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ProjectName != "ProjA" {
		t.Fatalf("unexpected db tracked addresses: %+v", items)
	}
}

func mustAtoi(t *testing.T, v string) int {
	t.Helper()
	n, err := strconv.Atoi(v)
	if err != nil {
		t.Fatalf("atoi: %v", err)
	}
	return n
}
