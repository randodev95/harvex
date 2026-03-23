//go:build integration

package integration_test

import (
	"context"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"rpc-indexer/internal/store"
)

func TestStoreUpsertAndListTrackedAddresses(t *testing.T) {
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
	st, err := store.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertSetupSource(ctx, store.SetupSource{
		RawDBType: "postgres", Host: "localhost", Port: 5432, DBName: "indexer", User: "postgres", PasswordEnv: "POSTGRES_PASSWORD", SSLMode: "disable",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertTrackedAddress(ctx, store.TrackedAddress{
		Address:            "0xd8da6bf26964af9d7eed9e03e53415d37aa96045",
		ChainID:            1,
		FetchLogs:          true,
		FetchTxns:          false,
		FetchTokenTransfer: true,
		ContractName:       "Wallet",
		ProjectName:        "ProjA",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertTrackedAddress(ctx, store.TrackedAddress{
		Address:            "0xd8da6bf26964af9d7eed9e03e53415d37aa96045",
		ChainID:            1,
		FetchLogs:          false,
		FetchTxns:          false,
		FetchTokenTransfer: true,
		ContractName:       "WalletV2",
		ProjectName:        "ProjA",
	}); err != nil {
		t.Fatal(err)
	}
	items, err := st.ListTrackedAddresses(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("expected one upserted record, got %d", len(items))
	}
	if items[0].ContractName != "WalletV2" || items[0].FetchLogs {
		t.Fatalf("expected updated record values, got %+v", items[0])
	}
}
