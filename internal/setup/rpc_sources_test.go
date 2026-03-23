package setup

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestMergeChainRPCSourcesAppendKeepsPrivatePrimary(t *testing.T) {
	existing := []ChainRPCSource{
		{
			ChainID:  1,
			Primary:  []string{"https://private-mainnet.example"},
			Fallback: []string{"https://old-fallback.example"},
		},
	}
	chainlist := map[int64][]string{
		1:  {"https://public-a.example", "https://public-b.example"},
		10: {"https://optimism-public.example"},
	}

	merged := MergeChainRPCSources(existing, chainlist, RPCMergeAppend)
	if len(merged) != 2 {
		t.Fatalf("expected 2 chains, got %d", len(merged))
	}
	mainnet := merged[0]
	if mainnet.ChainID != 1 {
		t.Fatalf("expected first chain 1, got %d", mainnet.ChainID)
	}
	if !slices.Equal(mainnet.Primary, []string{"https://private-mainnet.example"}) {
		t.Fatalf("unexpected primary list: %#v", mainnet.Primary)
	}
	if !slices.Equal(mainnet.Fallback, []string{
		"https://old-fallback.example",
		"https://public-a.example",
		"https://public-b.example",
	}) {
		t.Fatalf("unexpected fallback list: %#v", mainnet.Fallback)
	}
}

func TestMergeChainRPCSourcesReplaceReplacesFallback(t *testing.T) {
	existing := []ChainRPCSource{
		{
			ChainID:  1,
			Primary:  []string{"https://private-mainnet.example"},
			Fallback: []string{"https://old-fallback.example"},
		},
	}
	chainlist := map[int64][]string{
		1: {"https://public-a.example"},
	}

	merged := MergeChainRPCSources(existing, chainlist, RPCMergeReplace)
	if len(merged) != 1 {
		t.Fatalf("expected 1 chain, got %d", len(merged))
	}
	if !slices.Equal(merged[0].Primary, []string{"https://private-mainnet.example"}) {
		t.Fatalf("unexpected primary list: %#v", merged[0].Primary)
	}
	if !slices.Equal(merged[0].Fallback, []string{"https://public-a.example"}) {
		t.Fatalf("unexpected fallback list: %#v", merged[0].Fallback)
	}
}

func TestFetchChainlistRPCsFiltersAndExtracts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[
			{
				"chainId": 1,
				"rpc": [
					"https://mainnet-a.example",
					"wss://mainnet-ws.example",
					{"url":"https://mainnet-b.example"},
					"${INFURA_KEY}"
				]
			},
			{
				"chainId": 10,
				"rpc": [
					{"url":"https://optimism-a.example"}
				]
			}
		]`))
	}))
	defer srv.Close()

	got, err := FetchChainlistRPCs(context.Background(), http.DefaultClient, srv.URL)
	if err != nil {
		t.Fatalf("fetch rpcs: %v", err)
	}
	if !slices.Equal(got[1], []string{"https://mainnet-a.example", "https://mainnet-b.example"}) {
		t.Fatalf("unexpected chain 1 endpoints: %#v", got[1])
	}
	if !slices.Equal(got[10], []string{"https://optimism-a.example"}) {
		t.Fatalf("unexpected chain 10 endpoints: %#v", got[10])
	}
}
