package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	runtimecfg "rpc-indexer/internal/config/runtime"
	"rpc-indexer/internal/metrics"
	"rpc-indexer/internal/retry"
	"rpc-indexer/internal/setup"
	"rpc-indexer/internal/store"
)

func EnsureEmbedded(ctx context.Context) (func(), error) {
	return setup.MaybeEnsureEmbedded(ctx)
}

func StartMetricsServer(logger *slog.Logger, addr string) {
	go func() {
		mux := http.NewServeMux()
		mux.Handle("/metrics", metrics.Handler())
		mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		})
		mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ready"))
		})
		if err := http.ListenAndServe(addr, mux); err != nil {
			logger.Error("metrics server failed", "err", err)
		}
	}()
}

func NewRedisClient(cfg runtimecfg.Config) (*redis.Client, error) {
	if strings.HasPrefix(strings.ToLower(cfg.RedisAddr), "redis://") || strings.HasPrefix(strings.ToLower(cfg.RedisAddr), "rediss://") {
		opts, err := redis.ParseURL(cfg.RedisAddr)
		if err != nil {
			return nil, err
		}
		if cfg.RedisTLS != nil {
			opts.TLSConfig = cfg.RedisTLS
		}
		return redis.NewClient(opts), nil
	}
	return redis.NewClient(&redis.Options{
		Addr:      cfg.RedisAddr,
		Password:  cfg.RedisPassword,
		DB:        cfg.RedisDB,
		TLSConfig: cfg.RedisTLS,
	}), nil
}

func OpenStore(ctx context.Context, cfg runtimecfg.Config) (*store.Store, error) {
	poolCfg := store.PoolConfig{
		MaxConns:          cfg.DBPoolMaxConns,
		MinConns:          cfg.DBPoolMinConns,
		MaxConnLifetime:   cfg.DBPoolMaxLife,
		MaxConnIdleTime:   cfg.DBPoolMaxIdle,
		HealthCheckPeriod: cfg.DBPoolHealth,
	}
	var st *store.Store
	err := retry.Do(ctx, retry.Config{
		BaseDelay:  250 * time.Millisecond,
		MaxDelay:   3 * time.Second,
		MaxRetries: 5,
	}, func() error {
		attemptCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		var err error
		st, err = store.NewWithPoolConfig(attemptCtx, cfg.PostgresDSN, poolCfg)
		if err != nil {
			return err
		}
		if err := st.Ping(attemptCtx); err != nil {
			st.Close()
			return err
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("open store with retries: %w", err)
	}
	return st, nil
}
