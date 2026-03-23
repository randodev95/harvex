package setup

func RPCCandidatesForChain(cfg FileConfig, chainID int64) []string {
	out := make([]string, 0, 8)
	for _, src := range cfg.RPCSources {
		if src.ChainID != chainID {
			continue
		}
		out = append(out, src.Primary...)
		out = append(out, src.Fallback...)
		break
	}
	if cfg.RPCURL != "" {
		out = append(out, cfg.RPCURL)
	}
	return uniqueURLs(out)
}
