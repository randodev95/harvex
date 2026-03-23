package setup

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"rpc-indexer/internal/retry"
	"rpc-indexer/internal/rpc"
	"rpc-indexer/internal/store"

	"golang.org/x/term"
)

type Service struct {
	in  io.Reader
	out io.Writer
}

func NewService(in io.Reader, out io.Writer) *Service {
	return &Service{in: in, out: out}
}

func (s *Service) RunInteractive(ctx context.Context, path string) error {
	prompt := NewPrompter(s.in, s.out)

	useEmbedded, err := prompt.AskBool("use embedded postgres on this machine", true)
	if err != nil {
		return err
	}

	var cfg FileConfig
	cfg.Version = 1

	if useEmbedded {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		defaultData := filepath.Join(home, ".rpc-indexer", "pgdata")
		dataDir, err := prompt.AskString("embedded postgres data directory", defaultData, true)
		if err != nil {
			return err
		}
		port, err := prompt.AskInt("embedded postgres port", DefaultEmbeddedPort, 1)
		if err != nil {
			return err
		}
		dbName, err := prompt.AskString("database name", "indexer", true)
		if err != nil {
			return err
		}
		dbUser, err := prompt.AskString("database user", "indexer", true)
		if err != nil {
			return err
		}
		passwordEnv, err := prompt.AskString("env var holding embedded postgres password", "RPC_INDEXER_PG_PASSWORD", true)
		if err != nil {
			return err
		}
		cfg.Database = DatabaseConfig{
			Mode:      DatabaseModeEmbedded,
			RawDBType: "postgres",
			Embedded: EmbeddedPostgresConfig{
				DataDir:     dataDir,
				Port:        port,
				Name:        dbName,
				User:        dbUser,
				PasswordEnv: passwordEnv,
			},
		}
		SyncMirroredPostgres(&cfg)
	} else {
		rawDBType := "postgres"
		host, err := prompt.AskString("postgres host", "127.0.0.1", true)
		if err != nil {
			return err
		}
		port, err := prompt.AskInt("postgres port", 5432, 1)
		if err != nil {
			return err
		}
		name, err := prompt.AskString("postgres db name", "indexer", true)
		if err != nil {
			return err
		}
		user, err := prompt.AskString("postgres user", "postgres", true)
		if err != nil {
			return err
		}
		passwordEnv, err := prompt.AskString("postgres password env var", "POSTGRES_PASSWORD", true)
		if err != nil {
			return err
		}
		sslmode, err := prompt.AskString("postgres sslmode", "require", true)
		if err != nil {
			return err
		}
		cfg.Database = DatabaseConfig{
			Mode:      DatabaseModeExternal,
			RawDBType: rawDBType,
			Postgres: PostgresConfig{
				Host:        host,
				Port:        port,
				Name:        name,
				User:        user,
				PasswordEnv: passwordEnv,
				SSLMode:     sslmode,
			},
		}
	}

	if err := s.promptPasswordIfUnset(&cfg, prompt); err != nil {
		return err
	}

	rpcDefault := cfg.RPCURL
	if rpcDefault == "" {
		rpcDefault = os.Getenv("RPC_URL")
	}
	rpcURL, err := prompt.AskString("rpc url (optional; for wallet vs contract detection)", rpcDefault, false)
	if err != nil {
		return err
	}
	cfg.RPCURL = rpcURL

	for {
		spec, err := s.promptTrackedAddress(ctx, prompt, cfg.RPCURL)
		if err != nil {
			return err
		}
		cfg = MergeAddress(cfg, spec)

		more, err := prompt.AskBool("add another address", false)
		if err != nil {
			return err
		}
		if !more {
			break
		}
	}

	return s.Persist(ctx, path, cfg)
}

func (s *Service) promptPasswordIfUnset(cfg *FileConfig, prompt *Prompter) error {
	pg, err := EffectivePostgres(*cfg)
	if err != nil {
		return err
	}
	if os.Getenv(pg.PasswordEnv) != "" {
		return nil
	}
	label := fmt.Sprintf("postgres password (will export to %s for this process)", pg.PasswordEnv)
	_, _ = fmt.Fprintf(s.out, "%s: ", label)
	var pw string
	if term.IsTerminal(int(os.Stdin.Fd())) {
		raw, err := term.ReadPassword(int(os.Stdin.Fd()))
		_, _ = fmt.Fprintln(s.out)
		if err != nil {
			return err
		}
		pw = string(raw)
	} else {
		v, err := prompt.AskString(label, "", true)
		if err != nil {
			return err
		}
		pw = v
	}
	if pw == "" {
		return fmt.Errorf("password is required")
	}
	return os.Setenv(pg.PasswordEnv, pw)
}

func (s *Service) promptTrackedAddress(ctx context.Context, prompt *Prompter, rpcURL string) (AddressSpec, error) {
	address, err := prompt.AskString("address (0x...)", "", true)
	if err != nil {
		return AddressSpec{}, err
	}
	address = NormalizeAddress(address)
	if !IsLikelyEVMAddress(address) {
		return AddressSpec{}, fmt.Errorf("invalid address: %s", address)
	}
	chainID, err := prompt.AskInt("chain id", 1, 1)
	if err != nil {
		return AddressSpec{}, err
	}

	spec := AddressSpec{
		Address: address,
		ChainID: int64(chainID),
	}

	if rpcURL != "" {
		evm := rpc.NewEVMClient(rpcURL)
		code, err := evm.GetCode(ctx, spec.Address, "latest")
		if err != nil {
			_, _ = fmt.Fprintf(s.out, "warning: eth_getCode failed: %v (account_kind=unknown)\n", err)
			spec.AccountKind = "unknown"
		} else {
			spec.AccountKind = rpc.ClassifyAccountFromCode(code)
			switch spec.AccountKind {
			case rpc.AccountKindEOA:
				_, _ = fmt.Fprintln(s.out, "Detected externally owned account (wallet); contract event logs are usually empty.")
			case rpc.AccountKindContract:
				_, _ = fmt.Fprintln(s.out, "Detected contract bytecode at this address.")
			}
		}
	} else {
		spec.AccountKind = "unknown"
		_, _ = fmt.Fprintln(s.out, "No rpc url; skipping wallet/contract detection (account_kind=unknown).")
	}

	defLogs := true
	defTok := true
	if spec.AccountKind == rpc.AccountKindEOA {
		defLogs = false
		defTok = false
	}
	fetchLogs, err := prompt.AskBool("fetch logs", defLogs)
	if err != nil {
		return AddressSpec{}, err
	}
	fetchTxns, err := prompt.AskBool("fetch txns", true)
	if err != nil {
		return AddressSpec{}, err
	}
	fetchTokenTransfer, err := prompt.AskBool("fetch token transfer", defTok)
	if err != nil {
		return AddressSpec{}, err
	}

	if spec.AccountKind == rpc.AccountKindContract {
		abiPath, err := prompt.AskString("path to ABI json file (optional)", "", false)
		if err != nil {
			return AddressSpec{}, err
		}
		abiJSON, err := ReadABIFile(abiPath)
		if err != nil {
			return AddressSpec{}, err
		}
		spec.ABIJSON = abiJSON
	}

	contractName, err := prompt.AskString("contract name", "", true)
	if err != nil {
		return AddressSpec{}, err
	}
	projectName, err := prompt.AskString("project name", "", true)
	if err != nil {
		return AddressSpec{}, err
	}
	spec.FetchLogs = fetchLogs
	spec.FetchTxns = fetchTxns
	spec.FetchTokenTransfer = fetchTokenTransfer
	spec.ContractName = contractName
	spec.ProjectName = projectName
	return spec, nil
}

func (s *Service) Persist(ctx context.Context, path string, cfg FileConfig) error {
	SyncMirroredPostgres(&cfg)
	if err := ValidateConfig(cfg); err != nil {
		return fmt.Errorf("validate config: %w", err)
	}
	cleanup, err := MaybeEnsureEmbedded(ctx)
	if err != nil {
		return fmt.Errorf("embedded postgres: %w", err)
	}
	defer cleanup()

	dsn, passwordEnv, err := ResolvePostgresDSN(cfg)
	if err != nil {
		return err
	}
	st, err := store.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect store: %w", err)
	}
	defer st.Close()
	pingCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := retry.Do(pingCtx, retry.Config{
		BaseDelay:  250 * time.Millisecond,
		MaxDelay:   2 * time.Second,
		MaxRetries: 3,
	}, func() error {
		return st.Ping(pingCtx)
	}); err != nil {
		return fmt.Errorf("ping db: %w", err)
	}
	if err := st.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if err := st.UpsertSetupSource(ctx, store.SetupSource{
		RawDBType:   cfg.Database.RawDBType,
		Host:        cfg.Database.Postgres.Host,
		Port:        cfg.Database.Postgres.Port,
		DBName:      cfg.Database.Postgres.Name,
		User:        cfg.Database.Postgres.User,
		PasswordEnv: passwordEnv,
		SSLMode:     cfg.Database.Postgres.SSLMode,
	}); err != nil {
		return fmt.Errorf("upsert setup source: %w", err)
	}
	for _, a := range cfg.Addresses {
		kind := a.AccountKind
		if kind == "" {
			kind = "unknown"
		}
		if err := st.UpsertTrackedAddress(ctx, store.TrackedAddress{
			Address:            NormalizeAddress(a.Address),
			ChainID:            a.ChainID,
			AccountKind:        kind,
			ABIJSON:            a.ABIJSON,
			FetchLogs:          a.FetchLogs,
			FetchTxns:          a.FetchTxns,
			FetchTokenTransfer: a.FetchTokenTransfer,
			ContractName:       a.ContractName,
			ProjectName:        a.ProjectName,
		}); err != nil {
			return fmt.Errorf("upsert tracked address %s: %w", a.Address, err)
		}
	}
	if err := SaveConfig(path, cfg); err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	return nil
}

func (s *Service) AddAddress(ctx context.Context, path string) error {
	cfg, err := LoadConfig(path)
	if err != nil {
		return err
	}
	if err := s.promptPasswordIfUnset(&cfg, NewPrompter(s.in, s.out)); err != nil {
		return err
	}
	prompt := NewPrompter(s.in, s.out)
	spec, err := s.promptTrackedAddress(ctx, prompt, cfg.RPCURL)
	if err != nil {
		return err
	}
	cfg = MergeAddress(cfg, spec)
	return s.Persist(ctx, path, cfg)
}

func (s *Service) Validate(path string) error {
	cfg, err := LoadConfig(path)
	if err != nil {
		return err
	}
	SyncMirroredPostgres(&cfg)
	if err := ValidateConfig(cfg); err != nil {
		return err
	}
	return nil
}

func (s *Service) Doctor(ctx context.Context, path string) error {
	cfg, err := LoadConfig(path)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	SyncMirroredPostgres(&cfg)
	if err := ValidateConfig(cfg); err != nil {
		return fmt.Errorf("validate config: %w", err)
	}
	cleanup, err := MaybeEnsureEmbedded(ctx)
	if err != nil {
		return fmt.Errorf("embedded postgres: %w", err)
	}
	defer cleanup()

	dsn, _, err := ResolvePostgresDSN(cfg)
	if err != nil {
		return err
	}
	st, err := store.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect store: %w", err)
	}
	defer st.Close()
	if err := st.Ping(ctx); err != nil {
		return fmt.Errorf("ping db: %w", err)
	}
	if _, err := st.GetSetupSource(ctx); err != nil {
		return fmt.Errorf("setup metadata missing (run migrate then setup): %w", err)
	}
	return nil
}

func ResolvePath(pathFlag string) (string, error) {
	if pathFlag != "" {
		return pathFlag, nil
	}
	if env := os.Getenv("RPC_INDEXER_CONFIG"); env != "" {
		return env, nil
	}
	return DefaultConfigPath()
}
