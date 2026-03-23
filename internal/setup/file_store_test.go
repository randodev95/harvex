package setup

import (
	"path/filepath"
	"testing"
)

func TestSaveLoadRoundTripAndMerge(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.yaml")
	cfg := FileConfig{
		Version: 1,
		Database: DatabaseConfig{
			RawDBType: "postgres",
			Postgres: PostgresConfig{
				Host: "127.0.0.1", Port: 5432, Name: "db", User: "u", PasswordEnv: "POSTGRES_PASSWORD", SSLMode: "require",
			},
		},
		Addresses: []AddressSpec{{
			Address: "0xd8da6bf26964af9d7eed9e03e53415d37aa96045", ChainID: 1,
			FetchLogs: true, FetchTxns: true, FetchTokenTransfer: false,
			ContractName: "Vault", ProjectName: "Alpha",
		}},
	}
	if err := SaveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Addresses) != 1 || got.Database.Postgres.Host != "127.0.0.1" {
		t.Fatalf("unexpected loaded config: %+v", got)
	}

	got = MergeAddress(got, AddressSpec{
		Address: "0x1111111111111111111111111111111111111111", ChainID: 1,
		FetchLogs: false, FetchTxns: true, FetchTokenTransfer: true,
		ContractName: "Token", ProjectName: "Alpha",
	})
	if len(got.Addresses) != 2 {
		t.Fatalf("expected two addresses, got %d", len(got.Addresses))
	}
}

func TestValidateConfig(t *testing.T) {
	cfg := FileConfig{
		Version: 1,
		Database: DatabaseConfig{
			RawDBType: "postgres",
			Postgres: PostgresConfig{
				Host: "127.0.0.1", Port: 5432, Name: "db", User: "u", PasswordEnv: "POSTGRES_PASSWORD", SSLMode: "require",
			},
		},
		Addresses: []AddressSpec{{
			Address: "0xd8da6bf26964af9d7eed9e03e53415d37aa96045", ChainID: 1,
			FetchLogs: true, FetchTxns: true, FetchTokenTransfer: true,
			ContractName: "C", ProjectName: "P",
		}},
	}
	if err := ValidateConfig(cfg); err != nil {
		t.Fatalf("expected valid config, got %v", err)
	}
}

func TestValidateConfigEmbedded(t *testing.T) {
	cfg := FileConfig{
		Version: 1,
		Database: DatabaseConfig{
			Mode:      DatabaseModeEmbedded,
			RawDBType: "postgres",
			Embedded: EmbeddedPostgresConfig{
				DataDir:     "/tmp/pgdata",
				Port:        DefaultEmbeddedPort,
				PasswordEnv: "RPC_INDEXER_PG_PASSWORD",
			},
		},
		Addresses: []AddressSpec{{
			Address: "0xd8da6bf26964af9d7eed9e03e53415d37aa96045", ChainID: 1,
			FetchLogs: true, FetchTxns: true, FetchTokenTransfer: true,
			ContractName: "C", ProjectName: "P",
		}},
	}
	if err := ValidateConfig(cfg); err != nil {
		t.Fatalf("expected valid embedded config: %v", err)
	}
}
