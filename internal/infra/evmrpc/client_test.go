package evmrpc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

type rpcReq struct {
	ID     int           `json:"id"`
	Method string        `json:"method"`
	Params []any         `json:"params"`
}

func TestBatchCallObjects_PreservesRequestOrder(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var reqs []rpcReq
		if err := json.NewDecoder(r.Body).Decode(&reqs); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		resp := make([]map[string]any, 0, len(reqs))
		for i := len(reqs) - 1; i >= 0; i-- {
			tag, _ := reqs[i].Params[0].(string)
			resp = append(resp, map[string]any{
				"jsonrpc": "2.0",
				"id":      reqs[i].ID,
				"result": map[string]any{
					"number": tag,
				},
			})
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	c := New(srv.URL)
	params := [][]any{{"0x3", true}, {"0x1", true}, {"0x2", true}}
	blocks, err := c.BatchCallObjects(context.Background(), "eth_getBlockByNumber", params, 3)
	if err != nil {
		t.Fatalf("BatchCallObjects failed: %v", err)
	}
	if len(blocks) != 3 {
		t.Fatalf("expected 3 blocks, got %d", len(blocks))
	}
	got0, _ := blocks[0]["number"].(string)
	got1, _ := blocks[1]["number"].(string)
	got2, _ := blocks[2]["number"].(string)
	if got0 != "0x3" || got1 != "0x1" || got2 != "0x2" {
		t.Fatalf("unexpected order: %q %q %q", got0, got1, got2)
	}
}
