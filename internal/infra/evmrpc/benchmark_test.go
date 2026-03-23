package evmrpc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

type benchReq struct {
	ID     int           `json:"id"`
	Method string        `json:"method"`
	Params []any         `json:"params"`
}

func BenchmarkBatchCallObjects_64Blocks(b *testing.B) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var reqs []benchReq
		if err := json.NewDecoder(r.Body).Decode(&reqs); err != nil {
			b.Fatalf("decode request: %v", err)
		}
		resp := make([]map[string]any, 0, len(reqs))
		for _, req := range reqs {
			tag, _ := req.Params[0].(string)
			resp = append(resp, map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"number":     tag,
					"hash":       "0x123",
					"parentHash": "0x122",
					"timestamp":  "0x1",
				},
			})
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := New(srv.URL)
	params := make([][]any, 0, 64)
	for i := 0; i < 64; i++ {
		params = append(params, []any{"0x1", true})
	}
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := client.BatchCallObjects(ctx, "eth_getBlockByNumber", params, 32); err != nil {
			b.Fatal(err)
		}
	}
}
