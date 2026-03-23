package config

import (
	"crypto/tls"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"rpc-indexer/internal/setup"
)

type Config struct {
	ChainID          int64
	RPCURL           string
	RedisAddr        string
	RedisPassword    string
	RedisDB          int
	PostgresDSN      string
	JobStream        string
	JobGroup         string
	JobConsumer      string
	FeedbackStream   string
	MetricsAddr      string
	MinChunkSize     uint64
	MaxChunkSize     uint64
	InitialChunkSize uint64
	PlannerInterval  time.Duration
	MaxJobRetries    int
	DBPoolMaxConns   int32
	DBPoolMinConns   int32
	DBPoolMaxLife    time.Duration
	DBPoolMaxIdle    time.Duration
	DBPoolHealth     time.Duration
	WorkerFetchConcurrency int
	WorkerJobConcurrency   int
	QueueDequeueCount      int64
	QueueClaimCount        int64
	QueueMaxPendingJobs    int64
	AllowInsecureRPC bool
	RedisTLS         *tls.Config
}

func Load(role string) (Config, error) {
	path, _ := setup.ResolvePath("")
	setupCfg, setupErr := setup.LoadConfig(path)
	rpcFallback := ""
	if setupErr == nil {
		rpcFallback = setupCfg.RPCURL
	}

	cfg := Config{
		ChainID:          envInt64("CHAIN_ID", fallbackChainID(setupCfg, setupErr)),
		RPCURL:           envString("RPC_URL", rpcFallback),
		RedisAddr:        envString("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:    envString("REDIS_PASSWORD", ""),
		RedisDB:          envInt("REDIS_DB", 0),
		PostgresDSN:      envString("POSTGRES_DSN", fallbackPostgresDSN(setupCfg, setupErr)),
		JobStream:        envString("JOB_STREAM", "indexer:jobs"),
		JobGroup:         envString("JOB_GROUP", "indexer-workers"),
		FeedbackStream:   envString("FEEDBACK_STREAM", "indexer:feedback"),
		MetricsAddr:      envString("METRICS_ADDR", ":9090"),
		MinChunkSize:     uint64(envInt("MIN_CHUNK_SIZE", 25)),
		MaxChunkSize:     uint64(envInt("MAX_CHUNK_SIZE", 500)),
		InitialChunkSize: uint64(envInt("INITIAL_CHUNK_SIZE", 100)),
		PlannerInterval:  time.Duration(envInt("PLANNER_INTERVAL_SECONDS", 3)) * time.Second,
		MaxJobRetries:    envInt("MAX_JOB_RETRIES", 5),
		DBPoolMaxConns:   int32(envInt("DB_POOL_MAX_CONNS", 20)),
		DBPoolMinConns:   int32(envInt("DB_POOL_MIN_CONNS", 2)),
		DBPoolMaxLife:    time.Duration(envInt("DB_POOL_MAX_LIFETIME_SECONDS", 3600)) * time.Second,
		DBPoolMaxIdle:    time.Duration(envInt("DB_POOL_MAX_IDLE_SECONDS", 300)) * time.Second,
		DBPoolHealth:     time.Duration(envInt("DB_POOL_HEALTHCHECK_SECONDS", 60)) * time.Second,
		WorkerFetchConcurrency: envInt("WORKER_FETCH_CONCURRENCY", 8),
		WorkerJobConcurrency:   envInt("WORKER_JOB_CONCURRENCY", 2),
		QueueDequeueCount:      int64(envInt("QUEUE_DEQUEUE_COUNT", 16)),
		QueueClaimCount:        int64(envInt("QUEUE_CLAIM_COUNT", 16)),
		QueueMaxPendingJobs:    int64(envInt("QUEUE_MAX_PENDING_JOBS", 0)),
		AllowInsecureRPC: envBool("ALLOW_INSECURE_RPC", os.Getenv("APP_ENV") == "dev"),
	}

	if role == "worker" {
		cfg.JobConsumer = envString("JOB_CONSUMER", hostnameFallback())
	}

	if cfg.RPCURL == "" {
		return Config{}, fmt.Errorf("RPC_URL is required")
	}
	if !cfg.AllowInsecureRPC && strings.HasPrefix(strings.ToLower(cfg.RPCURL), "http://") {
		return Config{}, fmt.Errorf("insecure RPC_URL is not allowed; use https or set ALLOW_INSECURE_RPC=true")
	}
	if cfg.PostgresDSN == "" {
		return Config{}, fmt.Errorf("POSTGRES_DSN is required")
	}
	if cfg.MinChunkSize == 0 || cfg.MaxChunkSize == 0 || cfg.InitialChunkSize == 0 {
		return Config{}, fmt.Errorf("chunk sizes must be positive")
	}
	if cfg.MinChunkSize > cfg.MaxChunkSize {
		return Config{}, fmt.Errorf("MIN_CHUNK_SIZE must be <= MAX_CHUNK_SIZE")
	}
	if cfg.InitialChunkSize < cfg.MinChunkSize || cfg.InitialChunkSize > cfg.MaxChunkSize {
		return Config{}, fmt.Errorf("INITIAL_CHUNK_SIZE must be within [MIN_CHUNK_SIZE, MAX_CHUNK_SIZE]")
	}
	if cfg.WorkerFetchConcurrency <= 0 {
		return Config{}, fmt.Errorf("WORKER_FETCH_CONCURRENCY must be > 0")
	}
	if cfg.WorkerJobConcurrency <= 0 {
		return Config{}, fmt.Errorf("WORKER_JOB_CONCURRENCY must be > 0")
	}
	if cfg.QueueDequeueCount <= 0 {
		return Config{}, fmt.Errorf("QUEUE_DEQUEUE_COUNT must be > 0")
	}
	if cfg.QueueClaimCount <= 0 {
		return Config{}, fmt.Errorf("QUEUE_CLAIM_COUNT must be > 0")
	}
	if cfg.QueueMaxPendingJobs < 0 {
		return Config{}, fmt.Errorf("QUEUE_MAX_PENDING_JOBS must be >= 0")
	}
	if strings.HasPrefix(strings.ToLower(cfg.RedisAddr), "rediss://") || envBool("REDIS_TLS", false) {
		cfg.RedisTLS = &tls.Config{MinVersion: tls.VersionTLS12}
	}

	return cfg, nil
}

func hostnameFallback() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		return "worker-1"
	}
	return host
}

func envString(key, fallback string) string {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	return v
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func envInt64(key string, fallback int64) int64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return fallback
	}
	return n
}

func envBool(key string, fallback bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if v == "" {
		return fallback
	}
	switch v {
	case "1", "true", "yes", "y":
		return true
	case "0", "false", "no", "n":
		return false
	default:
		return fallback
	}
}

func fallbackPostgresDSN(cfg setup.FileConfig, err error) string {
	if err != nil {
		return ""
	}
	setup.SyncMirroredPostgres(&cfg)
	dsn, _, resolveErr := setup.ResolvePostgresDSN(cfg)
	if resolveErr != nil {
		return ""
	}
	return dsn
}

func fallbackChainID(cfg setup.FileConfig, err error) int64 {
	if err != nil {
		return 1
	}
	if len(cfg.Addresses) == 0 || cfg.Addresses[0].ChainID <= 0 {
		return 1
	}
	return cfg.Addresses[0].ChainID
}
