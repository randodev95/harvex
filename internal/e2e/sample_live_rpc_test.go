//go:build e2e

package e2e_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestSampleRun_PublicRPC_WithAddressBalance(t *testing.T) {
	// NOTE: rpcinfo.com currently does not list blockchain RPC endpoints in public fetches.
	// Override this URL with any free endpoint you prefer:
	//   SAMPLE_RPC_URL=https://your-free-rpc.example go test -tags=e2e ./internal/e2e -run TestSampleRun_PublicRPC_WithAddressBalance -v
	rpcURL := getenv("SAMPLE_RPC_URL", "https://ethereum-rpc.publicnode.com")
	address := getenv("SAMPLE_ADDRESS", "0xd8dA6BF26964aF9D7eEd9e03E53415D37aA96045")

	client := &http.Client{Timeout: 15 * time.Second}

	balanceHex, err := rpcCall(client, rpcURL, "eth_getBalance", []any{address, "latest"})
	if err != nil {
		t.Fatalf("eth_getBalance failed url=%s address=%s err=%v", rpcURL, address, err)
	}
	if balanceHex == "" || balanceHex == "0x" {
		t.Fatalf("unexpected empty balance for %s", address)
	}

	safeBlock, err := rpcCallObject(client, rpcURL, "eth_getBlockByNumber", []any{"safe", false})
	if err != nil {
		t.Fatalf("eth_getBlockByNumber(safe) failed: %v", err)
	}
	if _, ok := safeBlock["number"].(string); !ok {
		t.Fatalf("safe block missing number: %+v", safeBlock)
	}
}

func rpcCall(client *http.Client, url, method string, params []any) (string, error) {
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		Result string `json:"result"`
		Error  any    `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if out.Error != nil {
		return "", &rpcError{method: method}
	}
	return out.Result, nil
}

func rpcCallObject(client *http.Client, url, method string, params []any) (map[string]any, error) {
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out struct {
		Result map[string]any `json:"result"`
		Error  any            `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Error != nil {
		return nil, &rpcError{method: method}
	}
	return out.Result, nil
}

type rpcError struct {
	method string
}

func (e *rpcError) Error() string {
	return "rpc method failed: " + e.method
}

func getenv(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}
