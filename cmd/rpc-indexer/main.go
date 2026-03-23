package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"rpc-indexer/internal/app/addressfetch"
	"rpc-indexer/internal/app/headsync"
	operatorcfg "rpc-indexer/internal/config/operator"
	"rpc-indexer/internal/retry"
	"rpc-indexer/internal/setup"
	"rpc-indexer/internal/store"

	"gopkg.in/yaml.v3"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	switch os.Args[1] {
	case "setup":
		runSetup(os.Args[2:])
	case "migrate":
		runMigrate(os.Args[2:])
	case "sync-heads":
		runSyncHeads(os.Args[2:])
	case "fetch-address":
		runFetchAddress(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
}

func runSetup(args []string) {
	if len(args) > 0 {
		switch args[0] {
		case "add-address":
			runSetupAddAddress(args[1:])
			return
		case "validate":
			runSetupValidate(args[1:])
			return
		case "doctor":
			runSetupDoctor(args[1:])
			return
		case "sync-rpcs":
			runSetupSyncRPCs(args[1:])
			return
		}
	}
	fs := flag.NewFlagSet("setup", flag.ExitOnError)
	configPath := fs.String("config", "", "path to setup config file")
	_ = fs.Parse(args)

	path, err := setup.ResolvePath(*configPath)
	if err != nil {
		exitErr(err)
	}
	svc := setup.NewService(os.Stdin, os.Stdout)
	if err := svc.RunInteractive(context.Background(), path); err != nil {
		exitErr(err)
	}
	fmt.Fprintf(os.Stdout, "setup saved to %s\n", path)
}

func runSetupAddAddress(args []string) {
	fs := flag.NewFlagSet("setup add-address", flag.ExitOnError)
	configPath := fs.String("config", "", "path to setup config file")
	_ = fs.Parse(args)

	path, err := setup.ResolvePath(*configPath)
	if err != nil {
		exitErr(err)
	}
	svc := setup.NewService(os.Stdin, os.Stdout)
	if err := svc.AddAddress(context.Background(), path); err != nil {
		exitErr(err)
	}
	fmt.Fprintf(os.Stdout, "address added in %s\n", path)
}

func runSetupValidate(args []string) {
	fs := flag.NewFlagSet("setup validate", flag.ExitOnError)
	configPath := fs.String("config", "", "path to setup config file")
	_ = fs.Parse(args)

	path, err := setup.ResolvePath(*configPath)
	if err != nil {
		exitErr(err)
	}
	svc := setup.NewService(os.Stdin, os.Stdout)
	if err := svc.Validate(path); err != nil {
		exitErr(err)
	}
	fmt.Fprintln(os.Stdout, "setup config is valid")
}

func runSetupDoctor(args []string) {
	fs := flag.NewFlagSet("setup doctor", flag.ExitOnError)
	configPath := fs.String("config", "", "path to setup config file")
	_ = fs.Parse(args)

	path, err := setup.ResolvePath(*configPath)
	if err != nil {
		exitErr(err)
	}
	svc := setup.NewService(os.Stdin, os.Stdout)
	if err := svc.Doctor(context.Background(), path); err != nil {
		exitErr(err)
	}
	fmt.Fprintln(os.Stdout, "setup doctor passed")
}

func runMigrate(args []string) {
	fs := flag.NewFlagSet("migrate", flag.ExitOnError)
	configPath := fs.String("config", "", "path to setup config file")
	_ = fs.Parse(args)

	ctx := context.Background()
	cleanup, err := setup.MaybeEnsureEmbedded(ctx)
	if err != nil {
		exitErr(err)
	}
	defer cleanup()

	dsn, err := resolveAdminDSN(*configPath)
	if err != nil {
		exitErr(err)
	}
	var st *store.Store
	err = retry.Do(context.Background(), retry.Config{
		BaseDelay:  250 * time.Millisecond,
		MaxDelay:   3 * time.Second,
		MaxRetries: 5,
	}, func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var err error
		st, err = store.New(ctx, dsn)
		if err != nil {
			return err
		}
		return st.Ping(ctx)
	})
	if err != nil {
		exitErr(fmt.Errorf("connect db: %w", err))
	}
	defer st.Close()
	if err := st.Migrate(context.Background()); err != nil {
		exitErr(fmt.Errorf("migrate schema: %w", err))
	}
	fmt.Fprintln(os.Stdout, "migration complete")
}

func usage() {
	fmt.Fprintln(os.Stderr, "Usage:")
	fmt.Fprintln(os.Stderr, "  harvex setup [--config <path>]")
	fmt.Fprintln(os.Stderr, "  harvex setup add-address [--config <path>]")
	fmt.Fprintln(os.Stderr, "  harvex setup validate [--config <path>]")
	fmt.Fprintln(os.Stderr, "  harvex setup doctor [--config <path>]")
	fmt.Fprintln(os.Stderr, "  harvex setup sync-rpcs [--config <path>] [--mode append|replace] [--chainlist-url <url>] [--format yaml|json] [--output <path>] [--write]")
	fmt.Fprintln(os.Stderr, "  harvex migrate [--config <path>]")
	fmt.Fprintln(os.Stderr, "  harvex sync-heads [--config <path>]")
	fmt.Fprintln(os.Stderr, "  harvex fetch-address --address <0x...> [--config <path>] [--chain-id <id>] [--limit <n>] [--include-internal] [--rpc-url <url>] [--output <path>]")
}

func exitErr(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}

func resolveAdminDSN(pathFlag string) (string, error) {
	if envDSN := os.Getenv("POSTGRES_DSN"); envDSN != "" {
		return envDSN, nil
	}
	path, err := setup.ResolvePath(pathFlag)
	if err != nil {
		return "", err
	}
	cfg, err := setup.LoadConfig(path)
	if err != nil {
		return "", err
	}
	setup.SyncMirroredPostgres(&cfg)
	if err := setup.ValidateConfig(cfg); err != nil {
		return "", err
	}
	dsn, _, err := setup.ResolvePostgresDSN(cfg)
	return dsn, err
}

func runSetupSyncRPCs(args []string) {
	fs := flag.NewFlagSet("setup sync-rpcs", flag.ExitOnError)
	configPath := fs.String("config", "", "path to setup config file")
	mode := fs.String("mode", setup.RPCMergeAppend, "merge mode: append or replace")
	chainlistURL := fs.String("chainlist-url", setup.DefaultChainlistRPCsURL, "chainlist rpc source url")
	outFormat := fs.String("format", "yaml", "output format: yaml or json")
	outputPath := fs.String("output", "", "write output to file (defaults to stdout)")
	writeConfig := fs.Bool("write", true, "write merged rpc_sources back to config yaml")
	_ = fs.Parse(args)

	path, err := setup.ResolvePath(*configPath)
	if err != nil {
		exitErr(err)
	}
	cfg, err := setup.LoadConfig(path)
	if err != nil {
		exitErr(err)
	}

	modeVal := strings.ToLower(strings.TrimSpace(*mode))
	if modeVal != setup.RPCMergeAppend && modeVal != setup.RPCMergeReplace {
		exitErr(fmt.Errorf("invalid mode %q (use append or replace)", *mode))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	chainlistRPCs, err := setup.FetchChainlistRPCs(ctx, nil, *chainlistURL)
	if err != nil {
		exitErr(fmt.Errorf("fetch chainlist rpcs: %w", err))
	}
	cfg.RPCSources = setup.MergeChainRPCSources(cfg.RPCSources, chainlistRPCs, modeVal)

	if err := setup.ValidateConfig(cfg); err != nil {
		exitErr(fmt.Errorf("merged config validation failed: %w", err))
	}
	if *writeConfig {
		if err := setup.SaveConfig(path, cfg); err != nil {
			exitErr(fmt.Errorf("save config: %w", err))
		}
	}

	payload, err := marshalConfig(cfg, *outFormat)
	if err != nil {
		exitErr(err)
	}
	if *outputPath != "" {
		if err := os.WriteFile(*outputPath, payload, 0o600); err != nil {
			exitErr(fmt.Errorf("write output: %w", err))
		}
		fmt.Fprintf(os.Stdout, "synced rpc sources for %d chains and wrote %s\n", len(cfg.RPCSources), *outputPath)
		return
	}
	_, _ = os.Stdout.Write(payload)
	if len(payload) == 0 || payload[len(payload)-1] != '\n' {
		fmt.Fprintln(os.Stdout)
	}
}

func marshalConfig(cfg setup.FileConfig, format string) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", "yaml", "yml":
		return yaml.Marshal(cfg)
	case "json":
		return json.MarshalIndent(cfg, "", "  ")
	default:
		return nil, fmt.Errorf("unsupported format %q (use yaml or json)", format)
	}
}

func runSyncHeads(args []string) {
	fs := flag.NewFlagSet("sync-heads", flag.ExitOnError)
	configPath := fs.String("config", "", "path to setup config file")
	_ = fs.Parse(args)

	ctx := context.Background()
	cleanup, err := setup.MaybeEnsureEmbedded(ctx)
	if err != nil {
		exitErr(err)
	}
	defer cleanup()

	dsn, err := resolveAdminDSN(*configPath)
	if err != nil {
		exitErr(err)
	}
	st, err := store.New(ctx, dsn)
	if err != nil {
		exitErr(fmt.Errorf("connect store: %w", err))
	}
	defer st.Close()
	if err := st.Ping(ctx); err != nil {
		exitErr(fmt.Errorf("ping db: %w", err))
	}

	path, err := setup.ResolvePath(*configPath)
	if err != nil {
		exitErr(err)
	}
	cfg, err := setup.LoadConfig(path)
	if err != nil {
		exitErr(fmt.Errorf("load config: %w", err))
	}

	chainIDs, err := st.ListCheckpointChainIDs(ctx)
	if err != nil {
		exitErr(fmt.Errorf("list checkpoints: %w", err))
	}
	candidatesByChain := map[int64][]string{}
	for _, chainID := range chainIDs {
		candidatesByChain[chainID] = setup.RPCCandidatesForChain(cfg, chainID)
	}
	svc := headsync.New(st, os.Stdout)
	updated, total, err := svc.SyncLatestHeads(ctx, candidatesByChain)
	if err != nil {
		exitErr(err)
	}
	fmt.Fprintf(os.Stdout, "synced latest block for %d/%d chains\n", updated, total)
}

func syncLatestHeads(ctx context.Context, st *store.Store, cfg setup.FileConfig, out io.Writer, chainIDs []int64) (int, error) {
	candidatesByChain := map[int64][]string{}
	for _, chainID := range chainIDs {
		candidatesByChain[chainID] = setup.RPCCandidatesForChain(cfg, chainID)
	}
	svc := headsync.New(st, out)
	updated, _, err := svc.SyncLatestHeads(ctx, candidatesByChain)
	return updated, err
}

func runFetchAddress(args []string) {
	fs := flag.NewFlagSet("fetch-address", flag.ExitOnError)
	configPath := fs.String("config", "", "path to setup config file")
	address := fs.String("address", "", "target EVM address")
	chainID := fs.Int64("chain-id", 1, "chain id to resolve rpc source")
	limit := fs.Int("limit", 100, "max items per category")
	includeInternal := fs.Bool("include-internal", false, "include internal trace calls via trace/debug endpoints")
	rpcURL := fs.String("rpc-url", "", "optional rpc endpoint override")
	outputPath := fs.String("output", "", "optional output json file path")
	_ = fs.Parse(args)

	if *address == "" {
		exitErr(fmt.Errorf("--address is required"))
	}
	if *limit <= 0 {
		exitErr(fmt.Errorf("--limit must be > 0"))
	}
	addr := setup.NormalizeAddress(*address)
	if !setup.IsLikelyEVMAddress(addr) {
		exitErr(fmt.Errorf("invalid address %q", *address))
	}

	endpoint := strings.TrimSpace(*rpcURL)
	cfg := setup.FileConfig{}
	if endpoint == "" || strings.TrimSpace(*configPath) != "" {
		path, err := operatorcfg.ResolvePath(*configPath)
		if err != nil {
			exitErr(err)
		}
		cfg, err = operatorcfg.Load(path)
		if err != nil {
			exitErr(fmt.Errorf("load config: %w", err))
		}
	}
	if endpoint == "" {
		candidates := setup.RPCCandidatesForChain(cfg, *chainID)
		if len(candidates) == 0 {
			exitErr(fmt.Errorf("no rpc candidates found for chain_id=%d", *chainID))
		}
		endpoint = candidates[0]
	}

	out, err := fetchAddressData(context.Background(), endpoint, *chainID, addr, *limit, *includeInternal)
	if err != nil {
		exitErr(err)
	}
	payload, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		exitErr(err)
	}
	if *outputPath != "" {
		if err := os.WriteFile(*outputPath, payload, 0o600); err != nil {
			exitErr(fmt.Errorf("write output: %w", err))
		}
		fmt.Fprintf(os.Stdout, "wrote address output json to %s\n", *outputPath)
		return
	}
	_, _ = os.Stdout.Write(payload)
	fmt.Fprintln(os.Stdout)
}

func fetchAddressData(ctx context.Context, endpoint string, chainID int64, address string, limit int, includeInternal bool) (addressfetch.Output, error) {
	svc := addressfetch.New(endpoint)
	return svc.Fetch(ctx, chainID, address, limit, includeInternal)
}
