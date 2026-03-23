package addressfetch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

type fetchBenchReq struct {
	ID     int           `json:"id"`
	Method string        `json:"method"`
	Params []any         `json:"params"`
}

func BenchmarkFetchAddressTransactions_256Blocks(b *testing.B) {
	address := "0xabc"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var reqs []fetchBenchReq
		if err := json.NewDecoder(r.Body).Decode(&reqs); err != nil {
			b.Fatalf("decode request: %v", err)
		}
		resp := make([]map[string]any, 0, len(reqs))
		for _, req := range reqs {
			blockTag, _ := req.Params[0].(string)
			n, _ := strconv.ParseUint(blockTag[2:], 16, 64)
			resp = append(resp, map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"number": blockTag,
					"transactions": []any{
						map[string]any{
							"hash": "0x" + strconv.FormatUint(n, 16),
							"from": address,
							"to":   "0xdef",
						},
					},
				},
			})
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	ctx := context.Background()
	cases := []struct {
		name      string
		workers   int
		batchSize int
	}{
		{name: "seq_worker1_batch1", workers: 1, batchSize: 1},
		{name: "parallel_worker8_batch32", workers: 8, batchSize: 32},
	}
	for _, tc := range cases {
		tc := tc
		b.Run(tc.name, func(b *testing.B) {
			svc := New(srv.URL)
			svc.txFetchWorkers = tc.workers
			svc.blockBatchRPCSize = tc.batchSize
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := svc.fetchAddressTransactions(ctx, address, 1, 256, 128); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
