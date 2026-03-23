# harvex CLI

`harvex` is a production-oriented CLI for EVM indexing operations. It helps you configure sources, manage checkpoint state, and run address-level data fetches without forcing you into a specific app stack.

## Architecture at a glance

- `cmd/*`: thin process entrypoints and flag parsing
- `internal/app/*`: use-case orchestration (`addressfetch`, `headsync`, setup flows)
- `internal/domain/*`: cross-layer contracts/interfaces
- `internal/infra/*`: external adapters (`evmrpc`, `postgres`)
- `internal/platform/*`: process/bootstrap concerns (store open, metrics, embedded PG lifecycle)

## What harvex does

- Manages YAML setup config for database and tracked addresses
- Supports embedded PostgreSQL for local state and checkpoints
- Validates and persists setup metadata
- Syncs chain RPC fallbacks from Chainlist
- Syncs latest chain heads into checkpoint state

## Install (no `go run`)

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

New project? Run these in order and you will have a working local flow in minutes.

```bash
# 0) one-time config location (optional, if you don't want the default path)
export HARVEX_CONFIG="$HOME/.harvex/config.yaml"

# 1) interactive setup (writes to ~/.harvex/config.yaml by default)
harvex setup

# 2) migrate schema
harvex migrate

# 3) sync fallback RPCs from Chainlist
harvex setup sync-rpcs --mode append

# 4) sync latest chain heads into checkpoints
harvex sync-heads

# 5) fetch address data to JSON (no DB writes)
harvex fetch-address \
  --chain-id 1 \
  --address 0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48 \
  --limit 200 \
  --output "/tmp/address-fetch.json"
```

## Main commands

Use this list as a quick command index.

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

`--config` is optional in normal use. `harvex` resolves config automatically from:
1. `--config`
2. `HARVEX_CONFIG`
3. `~/.harvex/config.yaml`

## All CLI usage modes

This section explains the common ways teams run `harvex` in development and production.

### 1) Operator mode (setup and maintenance)

Use this mode to bootstrap and maintain environment configuration.

```bash
# first-time setup
harvex setup

# validate and health-check setup
harvex setup validate
harvex setup doctor

# schema migration
harvex migrate
```

### 2) RPC source sync mode (Chainlist fallback refresh)

Use this when you want to refresh fallback RPC endpoints without losing your private primary URLs.

```bash
# append Chainlist fallbacks
harvex setup sync-rpcs --mode append

# replace fallback and export as JSON without writing config
harvex setup sync-rpcs \
  --mode replace \
  --format json \
  --output "/tmp/config.json" \
  --write=false
```

### 3) State sync mode (latest head checkpoints)

Use this to update `safe_head_observed` for every tracked chain in checkpoint state.

```bash
harvex sync-heads
```

### 4) Address fetch mode (JSON output, no DB writes)

Use this for ad-hoc extraction and debugging, especially when you need a clean JSON artifact.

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

### 5) Service mode (long-running processes)

Run coordinator and worker independently for continuous indexing.

```bash
go run ./cmd/coordinator
go run ./cmd/worker
```

### 6) Config resolution

Set config once and keep commands clean.

```bash
# optional: explicit, shell-wide config path
export HARVEX_CONFIG="$HOME/.harvex/config.yaml"
```

In practice, most users run setup once and then rely on the default path.

### 7) Security defaults

- RPC URLs require `https://` by default.
- To allow insecure local RPC in development only, set `ALLOW_INSECURE_RPC=true`.
- Redis TLS is enabled when:
  - `REDIS_ADDR` is `rediss://...`, or
  - `REDIS_TLS=true`

## Production env template

Use this as a starting point and tune values for your workload.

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

Interactive setup walks through:
- Select embedded or external PostgreSQL
- Configure DB details
- Optional RPC URL for address classification
- Add addresses and save config

Tip: if you accept defaults, setup writes to `~/.harvex/config.yaml`, so subsequent commands can omit `--config`.

### `setup add-address`

Adds a single tracked address to an existing config file.

### `setup validate`

Validates config schema and required fields.

### `setup doctor`

Runs config and DB connectivity checks.

Run this first when something feels off (bad DSN, missing env var, unreachable DB).

### `setup sync-rpcs`

Fetches `https://chainlist.org/rpcs.json` and merges results into `rpc_sources`.

- `--mode append` (default): keep existing fallback and append Chainlist fallbacks
- `--mode replace`: replace fallback with latest Chainlist fallbacks
- `primary` RPCs stay user-controlled and always take precedence

Examples:

```bash
harvex setup sync-rpcs --mode append
```

```bash
harvex setup sync-rpcs --mode replace --format json --output "/tmp/config.json" --write=false
```

### `migrate`

Runs PostgreSQL schema migrations for state tables.

### `sync-heads`

Reads all `chain_id` values from `checkpoints`, fetches the latest block for each chain using configured RPC candidates, and updates `safe_head_observed`.

Example:

```bash
harvex sync-heads
```

### `fetch-address`

Fetches address data directly from RPC and returns JSON (no DB writes):
- transactions touching the address
- all logs emitted by that address
- optional internal calls (`--include-internal`) via trace/debug RPC methods

This command is intentionally read-only and is safe to use in environments where you do not want to mutate index state.

Example:

```bash
harvex fetch-address \
  --chain-id 1 \
  --address 0xA0b86991c6218b36c1d19d4a2e9eb0ce3606eb48 \
  --limit 200 \
  --include-internal \
  --output "/tmp/address-fetch.json"
```

## Real-world usage flows

### Full sync (first run)

```bash
harvex setup
harvex migrate
harvex setup sync-rpcs --mode append
harvex sync-heads
go run ./cmd/coordinator
go run ./cmd/worker
```

### Full sync (repeatable day-2 run)

```bash
harvex setup validate
harvex setup doctor
harvex setup sync-rpcs --mode append
harvex sync-heads
go run ./cmd/coordinator
go run ./cmd/worker
```

## Config file notes

RPC candidate order per chain:
1. `rpc_sources[].primary`
2. `rpc_sources[].fallback`
3. global `rpc_url`

That ordering ensures private/provider-specific endpoints remain preferred, with public fallbacks available for resiliency.

## Address data fetch test (JSON output, no DB writes)

Use this e2e test to fetch data for a random address and emit JSON output (transactions and all logs emitted by that address) with a configurable limit. You can also include internal call traces when the RPC supports trace/debug endpoints.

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
go test ./cmd/harvex ./internal/setup
```
