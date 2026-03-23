package runtime

import "rpc-indexer/internal/config"

type Config = config.Config

func Load(role string) (Config, error) {
	return config.Load(role)
}
