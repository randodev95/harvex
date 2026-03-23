# harvex CLI

Lightweight Go CLI for EVM indexing setup, checkpoint state, and RPC utility workflows.

## Architecture at a glance

- `cmd/*`: thin process entrypoints and flag parsing
- `internal/app/*`: use-case orchestration (`addressfetch`, `headsync`, setup flows)
- `internal/domain/*`: cross-layer contracts/interfaces
- `internal/infra/*`: external adapters (`evmrpc`, `postgres`)
- `internal/platform/*`: process/bootstrap concerns (store open, metrics, embedded PG lifecycle)

## What this CLI does

- Manages setup config (`yaml`) for database + tracked addresses
- Supports embedded PostgreSQL for local state
- Validates and persists setup metadata
- Syncs chain RPC fallbacks from Chainlist
- Syncs latest chain heads into checkpoint state

## Installable CLI (no `go run`)

From repo root:

```bash
chmod +x ./scripts/install.sh ./scripts/uninstall.sh
./scripts/install.sh
```

After install:

```bash
harvex --help
```

## Quick start (5 commands)

```bash
# 1) interactive setup
harvex setup --config "/Users/you/.harvex/config.yaml"

# 2) migrate schema
harvex migrate --config "/Users/you/.harvex/config.yaml"

# 3) sync fallback RPCs from Chainlist
harvex setup sync-rpcs --config "/Users/you/.harvex/config.yaml" --mode append

# 4) sync latest chain heads into checkpoints
harvex sync-heads --config "/Users/you/.harvex/config.yaml"

# 5) fetch address data to JSON (no DB writes)
harvex fetch-address \
  --config "/Users/you/.harvex/config.yaml" \
  --chain-id 1 \
  --address 0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48 \
  --limit 200 \
  --output "/tmp/address-fetch.json"
```

## Main commands

```bash
harvex setup [--config <path>]
harvex setup add-address [--config <path>]
harvex setup validate [--config <path>]
harvex setup doctor [--config <path>]
harvex setup sync-rpcs [--config <path>] [--mode append|replace] [--chainlist-url <url>] [--format yaml|json] [--output <path>] [--write]
harvex migrate [--config <path>]
harvex sync-heads [--config <path>]
harvex fetch-address --address <0x...> [--config <path>] [--chain-id <id>] [--limit <n>] [--include-internal] [--rpc-url <url>] [--output <path>]
```

## All CLI usage modes

This section groups every way to run the project.

### 1) Operator mode (setup and maintenance)

Use `harvex` to create/update config, validate setup, and run one-off maintenance.

```bash
# first-time setup
harvex setup --config "/Users/you/.harvex/config.yaml"

# validate and health-check setup
harvex setup validate --config "/Users/you/.harvex/config.yaml"
harvex setup doctor --config "/Users/you/.harvex/config.yaml"

# schema migration
harvex migrate --config "/Users/you/.harvex/config.yaml"
```

### 2) RPC source sync mode (Chainlist fallback refresh)

```bash
# append Chainlist fallbacks
harvex setup sync-rpcs --config "/Users/you/.harvex/config.yaml" --mode append

# replace fallback and export as JSON without writing config
harvex setup sync-rpcs \
  --config "/Users/you/.harvex/config.yaml" \
  --mode replace \
  --format json \
  --output "/tmp/config.json" \
  --write=false
```

### 3) State sync mode (latest head checkpoints)

```bash
harvex sync-heads --config "/Users/you/.harvex/config.yaml"
```

### 4) Address fetch mode (JSON output, no DB writes)

```bash
# stdout JSON
harvex fetch-address \
  --rpc-url https://ethereum-rpc.publicnode.com \
  --chain-id 1 \
  --address 0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48 \
  --limit 200

# file JSON + internal call traces
harvex fetch-address \
  --rpc-url https://ethereum-rpc.publicnode.com \
  --chain-id 1 \
  --address 0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48 \
  --limit 200 \
  --include-internal \
  --output "/tmp/address-fetch.json"
```

### 5) Service mode (long-running binaries)

Run coordinator and worker as independent processes.

```bash
go run ./cmd/coordinator
go run ./cmd/worker
```

### 6) Config resolution mode

Config path lookup order:
1. `--config`
2. `RPC_INDEXER_CONFIG`
3. `~/.harvex/config.yaml`

### 7) Security mode defaults

- RPC URLs require `https://` by default.
- To allow insecure local RPC in development only, set `ALLOW_INSECURE_RPC=true`.
- Redis TLS is enabled when:
  - `REDIS_ADDR` is `rediss://...`, or
  - `REDIS_TLS=true`

## Production env template

```bash
# core chain/runtime
export CHAIN_ID=1
export RPC_URL="https://your-rpc-provider.example"
export ALLOW_INSECURE_RPC=false

# redis
export REDIS_ADDR="rediss://user:pass@redis.example:6379/0"
export REDIS_TLS=true
export REDIS_PASSWORD=""
export REDIS_DB=0

# postgres
export POSTGRES_DSN="postgres://indexer:password@db.example:5432/indexer?sslmode=require"

# worker/coordinator tuning
export WORKER_FETCH_CONCURRENCY=8
export WORKER_JOB_CONCURRENCY=2
export QUEUE_DEQUEUE_COUNT=16
export QUEUE_CLAIM_COUNT=16
export QUEUE_MAX_PENDING_JOBS=200
export MIN_CHUNK_SIZE=25
export MAX_CHUNK_SIZE=500
export INITIAL_CHUNK_SIZE=100
export PLANNER_INTERVAL_SECONDS=3
export MAX_JOB_RETRIES=5

# pool sizing
export DB_POOL_MAX_CONNS=20
export DB_POOL_MIN_CONNS=2
export DB_POOL_MAX_LIFETIME_SECONDS=3600
export DB_POOL_MAX_IDLE_SECONDS=300
export DB_POOL_HEALTHCHECK_SECONDS=60

# observability
export METRICS_ADDR=":9090"
```

## Command details

### `setup`

Interactive setup flow:
- Select embedded or external PostgreSQL
- Configure DB details
- Optional RPC URL for address classification
- Add addresses and save config

### `setup add-address`

Adds one tracked address into existing config.

### `setup validate`

Validates config schema and fields.

### `setup doctor`

Runs config + DB connectivity checks.

### `setup sync-rpcs`

Fetches `https://chainlist.org/rpcs.json` and merges into `rpc_sources`.

- `--mode append` (default): keeps existing fallback and appends Chainlist fallbacks
- `--mode replace`: replaces fallback with latest Chainlist fallbacks
- `primary` RPCs remain user-controlled and take precedence

Examples:

```bash
harvex setup sync-rpcs --config "/Users/you/.harvex/config.yaml" --mode append
```

```bash
harvex setup sync-rpcs --config "/Users/you/.harvex/config.yaml" --mode replace --format json --output "/tmp/config.json" --write=false
```

### `migrate`

Runs Postgres schema migrations for state tables.

### `sync-heads`

Reads all `chain_id` values from `checkpoints`, fetches `latest` block for each chain using configured RPC candidates, and updates `safe_head_observed`.

Example:

```bash
harvex sync-heads --config "/Users/you/.harvex/config.yaml"
```

### `fetch-address`

Fetches address data directly from RPC and returns JSON (no DB writes):
- transactions touching the address
- all logs emitted by that address
- optional internal calls (`--include-internal`) via trace/debug RPC

Example:

```bash
harvex fetch-address \
  --config "/Users/you/.harvex/config.yaml" \
  --chain-id 1 \
  --address 0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48 \
  --limit 200 \
  --include-internal \
  --output "/tmp/address-fetch.json"
```

## Config file notes

RPC candidate order per chain:
1. `rpc_sources[].primary`
2. `rpc_sources[].fallback`
3. global `rpc_url`

## Address data fetch test (JSON output, no DB writes)

Use this e2e test to fetch data for a random address and emit JSON output (transactions and all logs emitted by that address) with a configurable limit. You can also optionally include internal call traces when the RPC supports trace/debug endpoints.

### Run

```bash
SAMPLE_RPC_URL="https://ethereum-rpc.publicnode.com" \
SAMPLE_ADDRESS="0xd8dA6BF26964aF9D7eEd9e03E53415D37aA96045" \
SAMPLE_LIMIT="50" \
SAMPLE_OUTPUT_JSON="/tmp/address-data.json" \
go test -tags=e2e ./internal/e2e -run TestAddressDataFetch_JSONOutput_WithLimit_AllTypes -v

# optional internal call traces
SAMPLE_INCLUDE_INTERNAL="true" \
SAMPLE_LIMIT="100" \
SAMPLE_ADDRESS="0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48" \
go test -tags=e2e ./internal/e2e -run TestAddressDataFetch_JSONOutput_WithLimit_AllTypes -v
```

If `SAMPLE_OUTPUT_JSON` is not set, JSON is printed in test logs.

## Test commands

```bash
go test ./...
go test ./cmd/rpc-indexer ./internal/setup
```
