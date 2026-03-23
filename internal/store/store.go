package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"rpc-indexer/internal/rpc"
)

type Store struct {
	pool *pgxpool.Pool
}

type SetupSource struct {
	RawDBType   string
	Host        string
	Port        int
	DBName      string
	User        string
	PasswordEnv string
	SSLMode     string
}

type TrackedAddress struct {
	Address            string
	ChainID            int64
	AccountKind        string
	ABIJSON            string
	FetchLogs          bool
	FetchTxns          bool
	FetchTokenTransfer bool
	ContractName       string
	ProjectName        string
}

type PoolConfig struct {
	MaxConns          int32
	MinConns          int32
	MaxConnLifetime   time.Duration
	MaxConnIdleTime   time.Duration
	HealthCheckPeriod time.Duration
}

func New(ctx context.Context, dsn string) (*Store, error) {
	return NewWithPoolConfig(ctx, dsn, PoolConfig{})
}

func NewWithPoolConfig(ctx context.Context, dsn string, poolCfg PoolConfig) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	if poolCfg.MaxConns > 0 {
		cfg.MaxConns = poolCfg.MaxConns
	}
	if poolCfg.MinConns > 0 {
		cfg.MinConns = poolCfg.MinConns
	}
	if poolCfg.MaxConnLifetime > 0 {
		cfg.MaxConnLifetime = poolCfg.MaxConnLifetime
	}
	if poolCfg.MaxConnIdleTime > 0 {
		cfg.MaxConnIdleTime = poolCfg.MaxConnIdleTime
	}
	if poolCfg.HealthCheckPeriod > 0 {
		cfg.HealthCheckPeriod = poolCfg.HealthCheckPeriod
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

func (s *Store) Migrate(ctx context.Context) error {
	const q = `
CREATE TABLE IF NOT EXISTS checkpoints (
  chain_id BIGINT PRIMARY KEY,
  indexed_through BIGINT NOT NULL DEFAULT 0,
  safe_head_observed BIGINT NOT NULL DEFAULT 0,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS blocks (
  chain_id BIGINT NOT NULL,
  block_number BIGINT NOT NULL,
  block_hash TEXT NOT NULL,
  parent_hash TEXT NOT NULL,
  block_timestamp BIGINT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (chain_id, block_hash)
);

CREATE INDEX IF NOT EXISTS blocks_chain_number_idx ON blocks (chain_id, block_number);

CREATE TABLE IF NOT EXISTS setup_sources (
  id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  raw_db_type TEXT NOT NULL,
  host TEXT NOT NULL,
  port INT NOT NULL,
  db_name TEXT NOT NULL,
  db_user TEXT NOT NULL,
  db_password TEXT NOT NULL DEFAULT '',
  db_password_env TEXT NOT NULL DEFAULT 'POSTGRES_PASSWORD',
  sslmode TEXT NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS tracked_addresses (
  address TEXT NOT NULL,
  chain_id BIGINT NOT NULL,
  fetch_logs BOOLEAN NOT NULL,
  fetch_txns BOOLEAN NOT NULL,
  fetch_token_transfer BOOLEAN NOT NULL,
  contract_name TEXT NOT NULL,
  project_name TEXT NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (project_name, chain_id, address)
);

ALTER TABLE setup_sources ADD COLUMN IF NOT EXISTS db_password_env TEXT NOT NULL DEFAULT 'POSTGRES_PASSWORD';
ALTER TABLE setup_sources ADD COLUMN IF NOT EXISTS db_password TEXT NOT NULL DEFAULT '';

ALTER TABLE tracked_addresses ADD COLUMN IF NOT EXISTS account_kind TEXT NOT NULL DEFAULT 'unknown';
ALTER TABLE tracked_addresses ADD COLUMN IF NOT EXISTS abi_json TEXT;
`
	_, err := s.pool.Exec(ctx, q)
	return err
}

func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *Store) EnsureCheckpoint(ctx context.Context, chainID int64) error {
	_, err := s.pool.Exec(ctx, `
INSERT INTO checkpoints(chain_id, indexed_through, safe_head_observed)
VALUES ($1, 0, 0)
ON CONFLICT (chain_id) DO NOTHING
`, chainID)
	return err
}

func (s *Store) Checkpoint(ctx context.Context, chainID int64) (indexedThrough uint64, safeObserved uint64, err error) {
	row := s.pool.QueryRow(ctx, `
SELECT indexed_through, safe_head_observed FROM checkpoints WHERE chain_id = $1
`, chainID)
	var idx, safe int64
	if err := row.Scan(&idx, &safe); err != nil {
		return 0, 0, err
	}
	return uint64(idx), uint64(safe), nil
}

func (s *Store) ListCheckpointChainIDs(ctx context.Context) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `
SELECT chain_id
FROM checkpoints
ORDER BY chain_id
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []int64
	for rows.Next() {
		var chainID int64
		if err := rows.Scan(&chainID); err != nil {
			return nil, err
		}
		out = append(out, chainID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) UpdateSafeHeadObserved(ctx context.Context, chainID int64, safe uint64) error {
	_, err := s.pool.Exec(ctx, `
UPDATE checkpoints SET safe_head_observed = $2, updated_at = NOW() WHERE chain_id = $1
`, chainID, int64(safe))
	return err
}

func (s *Store) PersistRangeAndAdvance(ctx context.Context, chainID int64, from, to uint64, blocks []rpc.BlockHeader) error {
	if len(blocks) == 0 {
		return fmt.Errorf("empty block range")
	}
	if blocks[0].Number != from || blocks[len(blocks)-1].Number != to {
		return fmt.Errorf("range mismatch got [%d..%d], expected [%d..%d]", blocks[0].Number, blocks[len(blocks)-1].Number, from, to)
	}
	for i := 1; i < len(blocks); i++ {
		if blocks[i].ParentHash != blocks[i-1].Hash {
			return fmt.Errorf("reorg detected at block=%d parent=%s expected=%s", blocks[i].Number, blocks[i].ParentHash, blocks[i-1].Hash)
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	batch := &pgx.Batch{}
	for _, block := range blocks {
		batch.Queue(`
INSERT INTO blocks(chain_id, block_number, block_hash, parent_hash, block_timestamp)
VALUES ($1,$2,$3,$4,$5)
ON CONFLICT (chain_id, block_hash) DO NOTHING
`, chainID, int64(block.Number), block.Hash, block.ParentHash, int64(block.Timestamp))
	}
	br := tx.SendBatch(ctx, batch)
	for range blocks {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return err
		}
	}
	if err := br.Close(); err != nil {
		return err
	}

	var indexedThrough int64
	if err := tx.QueryRow(ctx, `
SELECT indexed_through FROM checkpoints WHERE chain_id = $1 FOR UPDATE
`, chainID).Scan(&indexedThrough); err != nil {
		return err
	}
	if uint64(indexedThrough)+1 == from || (indexedThrough == 0 && from == 0) {
		_, err = tx.Exec(ctx, `
UPDATE checkpoints SET indexed_through = $2, updated_at = NOW() WHERE chain_id = $1
`, chainID, int64(to))
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) Rewind(ctx context.Context, chainID int64, rewindTo uint64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
DELETE FROM blocks WHERE chain_id = $1 AND block_number > $2
`, chainID, int64(rewindTo)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
UPDATE checkpoints SET indexed_through = $2, updated_at = NOW() WHERE chain_id = $1
`, chainID, int64(rewindTo)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) UpsertSetupSource(ctx context.Context, src SetupSource) error {
	_, err := s.pool.Exec(ctx, `
INSERT INTO setup_sources(id, raw_db_type, host, port, db_name, db_user, db_password, db_password_env, sslmode, updated_at)
VALUES (1, $1, $2, $3, $4, $5, '', $6, $7, NOW())
ON CONFLICT (id) DO UPDATE SET
  raw_db_type = EXCLUDED.raw_db_type,
  host = EXCLUDED.host,
  port = EXCLUDED.port,
  db_name = EXCLUDED.db_name,
  db_user = EXCLUDED.db_user,
  db_password_env = EXCLUDED.db_password_env,
  sslmode = EXCLUDED.sslmode,
  updated_at = NOW()
`, src.RawDBType, src.Host, src.Port, src.DBName, src.User, src.PasswordEnv, src.SSLMode)
	return err
}

func (s *Store) UpsertTrackedAddress(ctx context.Context, item TrackedAddress) error {
	kind := item.AccountKind
	if kind == "" {
		kind = "unknown"
	}
	var abi *string
	if item.ABIJSON != "" {
		abi = &item.ABIJSON
	}
	_, err := s.pool.Exec(ctx, `
INSERT INTO tracked_addresses(address, chain_id, account_kind, abi_json, fetch_logs, fetch_txns, fetch_token_transfer, contract_name, project_name, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,NOW())
ON CONFLICT (project_name, chain_id, address) DO UPDATE SET
  account_kind = EXCLUDED.account_kind,
  abi_json = EXCLUDED.abi_json,
  fetch_logs = EXCLUDED.fetch_logs,
  fetch_txns = EXCLUDED.fetch_txns,
  fetch_token_transfer = EXCLUDED.fetch_token_transfer,
  contract_name = EXCLUDED.contract_name,
  updated_at = NOW()
`, item.Address, item.ChainID, kind, abi, item.FetchLogs, item.FetchTxns, item.FetchTokenTransfer, item.ContractName, item.ProjectName)
	return err
}

func (s *Store) ListTrackedAddresses(ctx context.Context) ([]TrackedAddress, error) {
	rows, err := s.pool.Query(ctx, `
SELECT address, chain_id, account_kind, abi_json, fetch_logs, fetch_txns, fetch_token_transfer, contract_name, project_name
FROM tracked_addresses
ORDER BY project_name, chain_id, address
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []TrackedAddress
	for rows.Next() {
		var item TrackedAddress
		var abi *string
		if err := rows.Scan(
			&item.Address,
			&item.ChainID,
			&item.AccountKind,
			&abi,
			&item.FetchLogs,
			&item.FetchTxns,
			&item.FetchTokenTransfer,
			&item.ContractName,
			&item.ProjectName,
		); err != nil {
			return nil, err
		}
		if abi != nil {
			item.ABIJSON = *abi
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) GetSetupSource(ctx context.Context) (SetupSource, error) {
	var src SetupSource
	row := s.pool.QueryRow(ctx, `
SELECT raw_db_type, host, port, db_name, db_user, db_password_env, sslmode
FROM setup_sources
WHERE id = 1
`)
	err := row.Scan(&src.RawDBType, &src.Host, &src.Port, &src.DBName, &src.User, &src.PasswordEnv, &src.SSLMode)
	if err != nil {
		if err == pgx.ErrNoRows {
			return SetupSource{}, fmt.Errorf("setup source not found")
		}
		return SetupSource{}, err
	}
	return src, nil
}
