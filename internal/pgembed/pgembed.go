// Package pgembed starts a local PostgreSQL subprocess (via embedded-postgres) for single-machine deployments.
// Only one process on the machine should hold the data-dir lock and run Start(); others wait for TCP readiness.
package pgembed

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/gofrs/flock"
	"github.com/jackc/pgx/v5"
)

// Config controls the embedded PostgreSQL instance.
type Config struct {
	DataDir  string
	Port     uint32
	Database string
	Username string
	Password string
}

// EnsureRunning acquires an exclusive lock on the data directory, starts Postgres if this process is the lock holder,
// or waits until Postgres accepts connections. The returned cleanup stops the server and releases the lock only
// when this process was the lock holder; otherwise it is a no-op.
func EnsureRunning(ctx context.Context, cfg Config) (cleanup func(), err error) {
	if cfg.DataDir == "" {
		return nil, fmt.Errorf("pgembed: data_dir is required")
	}
	if cfg.Port == 0 {
		return nil, fmt.Errorf("pgembed: port is required")
	}
	if cfg.Database == "" || cfg.Username == "" {
		return nil, fmt.Errorf("pgembed: database and username are required")
	}

	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, fmt.Errorf("pgembed: mkdir data dir: %w", err)
	}

	lockPath := cfg.DataDir + "/.rpc-indexer-pg.lock"
	fl := flock.New(lockPath)

	holder, err := fl.TryLock()
	if err != nil {
		return nil, fmt.Errorf("pgembed: lock: %w", err)
	}

	if !holder {
		return waitAndNoopCleanup(ctx, cfg)
	}

	runtimeDir := cfg.DataDir + "/runtime"
	dataPath := cfg.DataDir + "/data"

	ep := embeddedpostgres.NewDatabase(
		embeddedpostgres.DefaultConfig().
			Username(cfg.Username).
			Password(cfg.Password).
			Database(cfg.Database).
			Port(cfg.Port).
			RuntimePath(runtimeDir).
			DataPath(dataPath).
			Logger(io.Discard).
			StartTimeout(60 * time.Second),
	)
	if err := ep.Start(); err != nil {
		_ = fl.Unlock()
		return nil, fmt.Errorf("pgembed: start: %w", err)
	}

	return func() {
		_ = ep.Stop()
		_ = fl.Unlock()
	}, nil
}

func embeddedDSN(cfg Config) string {
	host := net.JoinHostPort("127.0.0.1", fmt.Sprintf("%d", cfg.Port))
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(cfg.Username, cfg.Password),
		Host:   host,
		Path:   "/" + cfg.Database,
	}
	q := u.Query()
	q.Set("sslmode", "disable")
	u.RawQuery = q.Encode()
	return u.String()
}

func waitAndNoopCleanup(ctx context.Context, cfg Config) (func(), error) {
	dsn := embeddedDSN(cfg)

	backoff := 100 * time.Millisecond
	for {
		select {
		case <-ctx.Done():
			return func() {}, fmt.Errorf("pgembed: wait for postgres: %w", ctx.Err())
		default:
		}
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		conn, err := pgx.Connect(pingCtx, dsn)
		cancel()
		if err == nil {
			_ = conn.Close(ctx)
			return func() {}, nil
		}
		select {
		case <-ctx.Done():
			return func() {}, fmt.Errorf("pgembed: wait for postgres: %w", ctx.Err())
		case <-time.After(backoff):
		}
		if backoff < 2*time.Second {
			backoff *= 2
		}
	}
}
