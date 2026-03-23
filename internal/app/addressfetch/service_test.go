package addressfetch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

type request struct {
	ID     int           `json:"id"`
	Method string        `json:"method"`
	Params []interface{} `json:"params"`
}

func TestFetchAddressTransactions_ParallelDeterministicOrder(t *testing.T) {
	target := "0xabc"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			var batch []request
			if err := json.NewDecoder(r.Body).Decode(&batch); err == nil && len(batch) > 0 {
				resp := make([]map[string]any, 0, len(batch))
				for i := len(batch) - 1; i >= 0; i-- {
					tag, _ := batch[i].Params[0].(string)
					blockNum := mustParseHex(t, tag)
					time.Sleep(1 * time.Millisecond)
					resp = append(resp, map[string]any{
						"jsonrpc": "2.0",
						"id":      batch[i].ID,
						"result": map[string]any{
							"number": tag,
							"transactions": []any{
								map[string]any{"hash": "0x" + strconv.FormatUint(blockNum, 16), "from": target, "to": "0xdef"},
							},
						},
					})
				}
				_ = json.NewEncoder(w).Encode(resp)
				return
			}
		}
		t.Fatalf("expected batch request")
	}))
	defer srv.Close()

	svc := New(srv.URL)
	svc.txFetchWorkers = 4
	svc.blockBatchRPCSize = 2

	out, err := svc.fetchAddressTransactions(context.Background(), target, 1, 5, 3)
	if err != nil {
		t.Fatalf("fetchAddressTransactions failed: %v", err)
	}
	if len(out) != 3 {
		t.Fatalf("expected 3 results due to limit, got %d", len(out))
	}
	hash0, _ := out[0]["hash"].(string)
	hash1, _ := out[1]["hash"].(string)
	hash2, _ := out[2]["hash"].(string)
	if hash0 != "0x1" || hash1 != "0x2" || hash2 != "0x3" {
		t.Fatalf("unexpected deterministic ordering: %q %q %q", hash0, hash1, hash2)
	}
}

func mustParseHex(t *testing.T, raw string) uint64 {
	t.Helper()
	v := strings.TrimPrefix(raw, "0x")
	n, err := strconv.ParseUint(v, 16, 64)
	if err != nil {
		t.Fatalf("parse hex: %v", err)
	}
	return n
}
