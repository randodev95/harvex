package setup

import (
	"slices"
	"testing"
)

func TestRPCCandidatesForChain_PrioritizesPrimaryThenFallbackThenGlobal(t *testing.T) {
	cfg := FileConfig{
		RPCURL: "https://global.example",
		RPCSources: []ChainRPCSource{
			{
				ChainID:  1,
				Primary:  []string{"https://private-1.example"},
				Fallback: []string{"https://public-1a.example", "https://public-1b.example"},
			},
		},
	}

	got := RPCCandidatesForChain(cfg, 1)
	want := []string{
		"https://private-1.example",
		"https://public-1a.example",
		"https://public-1b.example",
		"https://global.example",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("unexpected candidates: got=%#v want=%#v", got, want)
	}
}

func TestRPCCandidatesForChain_UnknownChainFallsBackToGlobal(t *testing.T) {
	cfg := FileConfig{
		RPCURL: "https://global.example",
		RPCSources: []ChainRPCSource{
			{
				ChainID:  1,
				Primary:  []string{"https://private-1.example"},
				Fallback: []string{"https://public-1a.example"},
			},
		},
	}

	got := RPCCandidatesForChain(cfg, 137)
	want := []string{"https://global.example"}
	if !slices.Equal(got, want) {
		t.Fatalf("unexpected candidates: got=%#v want=%#v", got, want)
	}
}
