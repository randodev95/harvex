package operator

import "rpc-indexer/internal/setup"

type FileConfig = setup.FileConfig

func Load(path string) (FileConfig, error) {
	return setup.LoadConfig(path)
}

func ResolvePath(pathFlag string) (string, error) {
	return setup.ResolvePath(pathFlag)
}
