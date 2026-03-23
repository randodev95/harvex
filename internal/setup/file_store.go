package setup

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const (
	defaultDirName  = ".rpc-indexer"
	defaultFileName = "config.yaml"
)

func DefaultConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, defaultDirName, defaultFileName), nil
}

func LoadConfig(path string) (FileConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return FileConfig{}, err
	}
	var cfg FileConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return FileConfig{}, err
	}
	return cfg, nil
}

func SaveConfig(path string, cfg FileConfig) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	return nil
}

func MergeAddress(cfg FileConfig, spec AddressSpec) FileConfig {
	spec.Address = NormalizeAddress(spec.Address)
	for i := range cfg.Addresses {
		current := cfg.Addresses[i]
		if NormalizeAddress(current.Address) == spec.Address &&
			current.ProjectName == spec.ProjectName &&
			current.ChainID == spec.ChainID {
			if spec.ABIJSON == "" {
				spec.ABIJSON = current.ABIJSON
			}
			if spec.AccountKind == "" {
				spec.AccountKind = current.AccountKind
			}
			cfg.Addresses[i] = spec
			return cfg
		}
	}
	cfg.Addresses = append(cfg.Addresses, spec)
	return cfg
}

func ValidateConfig(cfg FileConfig) error {
	mode := DatabaseMode(cfg.Database)
	switch mode {
	case DatabaseModeExternal:
		if cfg.Database.RawDBType != "postgres" {
			return fmt.Errorf("unsupported raw db type %q", cfg.Database.RawDBType)
		}
		pg := cfg.Database.Postgres
		if pg.Host == "" || pg.Name == "" || pg.User == "" {
			return fmt.Errorf("postgres host/name/user are required")
		}
		if pg.Port <= 0 || pg.Port > 65535 {
			return fmt.Errorf("postgres port must be within 1..65535")
		}
		if pg.PasswordEnv == "" {
			return fmt.Errorf("postgres password_env is required")
		}
		if err := ValidateSSLMode(pg.SSLMode, os.Getenv("APP_ENV") == "dev"); err != nil {
			return err
		}
	case DatabaseModeEmbedded:
		if cfg.Database.Embedded.DataDir == "" {
			return fmt.Errorf("embedded data_dir is required")
		}
		port := cfg.Database.Embedded.Port
		if port == 0 {
			port = DefaultEmbeddedPort
		}
		if port <= 0 || port > 65535 {
			return fmt.Errorf("embedded port must be within 1..65535")
		}
	default:
		return fmt.Errorf("unsupported database.mode %q", cfg.Database.Mode)
	}
	for _, item := range cfg.Addresses {
		if !IsLikelyEVMAddress(item.Address) {
			return fmt.Errorf("invalid address %q", item.Address)
		}
		if item.ProjectName == "" || item.ContractName == "" {
			return fmt.Errorf("project_name and contract_name are required")
		}
		if item.AccountKind != "" {
			switch item.AccountKind {
			case "eoa", "contract", "unknown":
			default:
				return fmt.Errorf("invalid account_kind %q for address %s", item.AccountKind, item.Address)
			}
		}
	}
	seenChain := map[int64]struct{}{}
	for _, src := range cfg.RPCSources {
		if src.ChainID <= 0 {
			return fmt.Errorf("rpc_sources chain_id must be positive")
		}
		if _, exists := seenChain[src.ChainID]; exists {
			return fmt.Errorf("duplicate rpc_sources chain_id %d", src.ChainID)
		}
		seenChain[src.ChainID] = struct{}{}
		if len(src.Primary) == 0 && len(src.Fallback) == 0 {
			return fmt.Errorf("rpc_sources chain_id %d must have primary or fallback urls", src.ChainID)
		}
		for _, u := range append(append([]string{}, src.Primary...), src.Fallback...) {
			if _, ok := sanitizeRPCURL(u); !ok {
				return fmt.Errorf("invalid rpc url %q for chain_id %d", u, src.ChainID)
			}
		}
	}
	return nil
}
