package setup

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const DefaultEmbeddedPort = 55432

type FileConfig struct {
	Version    int              `yaml:"version"`
	RPCURL     string           `yaml:"rpc_url,omitempty"`
	RPCSources []ChainRPCSource `yaml:"rpc_sources,omitempty"`
	Database   DatabaseConfig   `yaml:"database"`
	Addresses  []AddressSpec    `yaml:"addresses"`
}

type ChainRPCSource struct {
	ChainID  int64    `yaml:"chain_id" json:"chain_id"`
	Primary  []string `yaml:"primary,omitempty" json:"primary,omitempty"`
	Fallback []string `yaml:"fallback,omitempty" json:"fallback,omitempty"`
}

type DatabaseConfig struct {
	Mode      string                 `yaml:"mode,omitempty"`
	RawDBType string                 `yaml:"raw_db_type"`
	Postgres  PostgresConfig         `yaml:"postgres"`
	Embedded  EmbeddedPostgresConfig `yaml:"embedded,omitempty"`
}

type PostgresConfig struct {
	Host        string `yaml:"host"`
	Port        int    `yaml:"port"`
	Name        string `yaml:"name"`
	User        string `yaml:"user"`
	PasswordEnv string `yaml:"password_env"`
	SSLMode     string `yaml:"sslmode"`
}

type EmbeddedPostgresConfig struct {
	DataDir     string `yaml:"data_dir"`
	Port        int    `yaml:"port,omitempty"`
	Name        string `yaml:"name,omitempty"`
	User        string `yaml:"user,omitempty"`
	PasswordEnv string `yaml:"password_env,omitempty"`
}

type AddressSpec struct {
	Address            string `yaml:"address"`
	ChainID            int64  `yaml:"chain_id"`
	AccountKind        string `yaml:"account_kind,omitempty"`
	ABIJSON            string `yaml:"abi_json,omitempty"`
	FetchLogs          bool   `yaml:"fetch_logs"`
	FetchTxns          bool   `yaml:"fetch_txns"`
	FetchTokenTransfer bool   `yaml:"fetch_token_transfer"`
	ContractName       string `yaml:"contract_name"`
	ProjectName        string `yaml:"project_name"`
}

func (p PostgresConfig) BuildDSN(password string) (string, error) {
	u := &url.URL{
		Scheme: "postgres",
		Host:   p.Host + ":" + strconv.Itoa(p.Port),
		Path:   "/" + p.Name,
	}
	if password == "" {
		u.User = url.User(p.User)
	} else {
		u.User = url.UserPassword(p.User, password)
	}
	q := u.Query()
	q.Set("sslmode", strings.ToLower(p.SSLMode))
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func ValidateSSLMode(mode string, allowDisable bool) error {
	mode = strings.ToLower(strings.TrimSpace(mode))
	switch mode {
	case "disable":
		if allowDisable {
			return nil
		}
		return fmt.Errorf("sslmode=disable is not allowed outside dev")
	case "allow", "prefer", "require", "verify-ca", "verify-full":
		return nil
	default:
		return fmt.Errorf("unsupported sslmode %q", mode)
	}
}
