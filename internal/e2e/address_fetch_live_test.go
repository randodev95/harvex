//go:build e2e

package e2e_test

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"

	"rpc-indexer/internal/app/addressfetch"
	"rpc-indexer/internal/setup"
)

func TestAddressDataFetch_JSONOutput_WithLimit_AllTypes(t *testing.T) {
	rpcURL := getenv("SAMPLE_RPC_URL", "https://ethereum-rpc.publicnode.com")
	address := setup.NormalizeAddress(getenv("SAMPLE_ADDRESS", "0xd8da6bf26964af9d7eed9e03e53415d37aa96045"))
	limit := getenvInt("SAMPLE_LIMIT", 50)
	includeInternal := getenvBool("SAMPLE_INCLUDE_INTERNAL", false)
	if limit <= 0 {
		t.Fatalf("SAMPLE_LIMIT must be positive, got %d", limit)
	}
	if !setup.IsLikelyEVMAddress(address) {
		t.Fatalf("invalid SAMPLE_ADDRESS: %s", address)
	}

	out, err := addressfetch.New(rpcURL).Fetch(context.Background(), 1, address, limit, includeInternal)
	if err != nil {
		t.Fatalf("fetch address data: %v", err)
	}

	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		t.Fatalf("marshal output json: %v", err)
	}

	if outputPath := os.Getenv("SAMPLE_OUTPUT_JSON"); outputPath != "" {
		if err := os.WriteFile(outputPath, data, 0o600); err != nil {
			t.Fatalf("write output json to %s: %v", outputPath, err)
		}
		t.Logf("wrote output json to %s", outputPath)
	} else {
		t.Logf("address data output:\n%s", string(data))
	}
}

func getenvInt(k string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func getenvBool(k string, fallback bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(k)))
	if v == "" {
		return fallback
	}
	switch v {
	case "1", "true", "yes", "y":
		return true
	case "0", "false", "no", "n":
		return false
	default:
		return fallback
	}
}
