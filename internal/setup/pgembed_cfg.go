package setup

import (
	"context"
	"fmt"
	"os"

	"rpc-indexer/internal/pgembed"
)

// ParseEmbeddedPostgres returns pgembed.Config when database.mode is embedded and configuration is valid.
func ParseEmbeddedPostgres(cfg FileConfig) (pgembed.Config, bool, error) {
	if DatabaseMode(cfg.Database) != DatabaseModeEmbedded {
		return pgembed.Config{}, false, nil
	}
	e := cfg.Database.Embedded
	if e.DataDir == "" {
		return pgembed.Config{}, true, fmt.Errorf("embedded data_dir is required")
	}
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
	passEnv := e.PasswordEnv
	if passEnv == "" {
		passEnv = "RPC_INDEXER_PG_PASSWORD"
	}
	password := os.Getenv(passEnv)
	if password == "" {
		return pgembed.Config{}, true, fmt.Errorf("env var %s is required for embedded postgres password", passEnv)
	}
	return pgembed.Config{
		DataDir:  e.DataDir,
		Port:     uint32(port),
		Database: name,
		Username: user,
		Password: password,
	}, true, nil
}

// MaybeEnsureEmbedded starts embedded Postgres when config uses embedded mode and POSTGRES_DSN is unset.
func MaybeEnsureEmbedded(ctx context.Context) (cleanup func(), err error) {
	cleanup = func() {}
	if os.Getenv("POSTGRES_DSN") != "" {
		return cleanup, nil
	}
	path, err := ResolvePath("")
	if err != nil {
		return cleanup, nil
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		return cleanup, nil
	}
	ec, ok, err := ParseEmbeddedPostgres(cfg)
	if err != nil {
		return nil, err
	}
	if !ok {
		return cleanup, nil
	}
	return pgembed.EnsureRunning(ctx, ec)
}
