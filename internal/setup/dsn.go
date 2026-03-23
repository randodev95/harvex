package setup

import (
	"fmt"
	"os"
	"strings"
)

// SyncMirroredPostgres copies effective TCP settings into database.postgres for YAML and UpsertSetupSource.
func SyncMirroredPostgres(cfg *FileConfig) {
	if DatabaseMode(cfg.Database) != DatabaseModeEmbedded {
		return
	}
	cfg.Database.RawDBType = "postgres"
	pg, err := EffectivePostgres(*cfg)
	if err != nil {
		return
	}
	cfg.Database.Postgres = pg
}

const (
	DatabaseModeExternal = "external"
	DatabaseModeEmbedded = "embedded"
)

// DatabaseMode returns normalized database.mode; empty means external (backward compatible).
func DatabaseMode(d DatabaseConfig) string {
	m := strings.ToLower(strings.TrimSpace(d.Mode))
	switch m {
	case "", DatabaseModeExternal:
		return DatabaseModeExternal
	case DatabaseModeEmbedded:
		return DatabaseModeEmbedded
	default:
		return ""
	}
}

// EffectivePostgres returns connection parameters used to build a DSN (mirrors embedded into postgres fields when mode is embedded).
func EffectivePostgres(cfg FileConfig) (PostgresConfig, error) {
	mode := DatabaseMode(cfg.Database)
	switch mode {
	case DatabaseModeExternal:
		pg := cfg.Database.Postgres
		if cfg.Database.RawDBType != "postgres" {
			return PostgresConfig{}, fmt.Errorf("unsupported raw db type %q", cfg.Database.RawDBType)
		}
		return pg, nil
	case DatabaseModeEmbedded:
		e := cfg.Database.Embedded
		port := e.Port
		if port <= 0 {
			port = DefaultEmbeddedPort
		}
		name := e.Name
		if name == "" {
			name = "indexer"
		}
		user := e.User
		if user == "" {
			user = "indexer"
		}
		passwordEnv := e.PasswordEnv
		if passwordEnv == "" {
			passwordEnv = "RPC_INDEXER_PG_PASSWORD"
		}
		if e.DataDir == "" {
			return PostgresConfig{}, fmt.Errorf("embedded data_dir is required")
		}
		return PostgresConfig{
			Host:        "127.0.0.1",
			Port:        port,
			Name:        name,
			User:        user,
			PasswordEnv: passwordEnv,
			SSLMode:     "disable",
		}, nil
	default:
		return PostgresConfig{}, fmt.Errorf("unsupported database.mode %q", cfg.Database.Mode)
	}
}

// ResolvePostgresDSN builds a DSN from file config and the password from the configured env var.
func ResolvePostgresDSN(cfg FileConfig) (dsn string, passwordEnv string, err error) {
	pg, err := EffectivePostgres(cfg)
	if err != nil {
		return "", "", err
	}
	passwordEnv = pg.PasswordEnv
	password := os.Getenv(passwordEnv)
	if password == "" {
		return "", passwordEnv, fmt.Errorf("env var %s is required for postgres password", passwordEnv)
	}
	dsn, err = pg.BuildDSN(password)
	if err != nil {
		return "", passwordEnv, fmt.Errorf("build dsn: %w", err)
	}
	return dsn, passwordEnv, nil
}
