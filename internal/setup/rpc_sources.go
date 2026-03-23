package setup

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"sort"
	"strings"
)

const (
	DefaultChainlistRPCsURL = "https://chainlist.org/rpcs.json"
	RPCMergeAppend          = "append"
	RPCMergeReplace         = "replace"
)

type chainlistEntry struct {
	ChainID int64             `json:"chainId"`
	RPC     []json.RawMessage `json:"rpc"`
}

type chainlistRPCObj struct {
	URL string `json:"url"`
}

func FetchChainlistRPCs(ctx context.Context, client *http.Client, sourceURL string) (map[int64][]string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("chainlist request failed with status %d", resp.StatusCode)
	}

	var entries []chainlistEntry
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		return nil, fmt.Errorf("decode chainlist response: %w", err)
	}
	out := make(map[int64][]string, len(entries))
	for _, entry := range entries {
		if entry.ChainID <= 0 {
			continue
		}
		var endpoints []string
		for _, raw := range entry.RPC {
			if u, ok := decodeRPCURL(raw); ok {
				endpoints = append(endpoints, u)
			}
		}
		endpoints = uniqueURLs(endpoints)
		if len(endpoints) > 0 {
			out[entry.ChainID] = endpoints
		}
	}
	return out, nil
}

func MergeChainRPCSources(existing []ChainRPCSource, chainlist map[int64][]string, mode string) []ChainRPCSource {
	if mode != RPCMergeReplace {
		mode = RPCMergeAppend
	}
	byChain := make(map[int64]ChainRPCSource, len(existing))
	for _, src := range existing {
		src.Primary = uniqueURLs(src.Primary)
		src.Fallback = uniqueURLs(src.Fallback)
		byChain[src.ChainID] = src
	}
	for chainID, fallbacks := range chainlist {
		src, ok := byChain[chainID]
		if !ok {
			byChain[chainID] = ChainRPCSource{
				ChainID:  chainID,
				Fallback: uniqueURLs(fallbacks),
			}
			continue
		}
		if mode == RPCMergeReplace {
			src.Fallback = uniqueURLs(fallbacks)
		} else {
			src.Fallback = uniqueURLs(append(src.Fallback, fallbacks...))
		}
		byChain[chainID] = src
	}

	out := make([]ChainRPCSource, 0, len(byChain))
	for _, src := range byChain {
		out = append(out, src)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ChainID < out[j].ChainID })
	return out
}

func decodeRPCURL(raw json.RawMessage) (string, bool) {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return sanitizeRPCURL(s)
	}
	var obj chainlistRPCObj
	if err := json.Unmarshal(raw, &obj); err == nil {
		return sanitizeRPCURL(obj.URL)
	}
	return "", false
}

func sanitizeRPCURL(u string) (string, bool) {
	u = strings.TrimSpace(u)
	if u == "" {
		return "", false
	}
	if strings.Contains(u, "${") {
		return "", false
	}
	lower := strings.ToLower(u)
	if strings.HasPrefix(lower, "http://") {
		if !(os.Getenv("APP_ENV") == "dev" || strings.EqualFold(os.Getenv("ALLOW_INSECURE_RPC"), "true")) {
			return "", false
		}
		return u, true
	}
	if !strings.HasPrefix(lower, "https://") {
		return "", false
	}
	return u, true
}

func uniqueURLs(in []string) []string {
	out := make([]string, 0, len(in))
	for _, u := range in {
		clean, ok := sanitizeRPCURL(u)
		if !ok {
			continue
		}
		if !slices.Contains(out, clean) {
			out = append(out, clean)
		}
	}
	return out
}
