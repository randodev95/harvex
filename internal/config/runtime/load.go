package runtime

import "harvex/internal/config"

type Config = config.Config

func Load(role string) (Config, error) {
	return config.Load(role)
}
