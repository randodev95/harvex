package rpc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestEVMClientSafeHeadAndBlock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string            `json:"method"`
			Params []json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		switch req.Method {
		case "eth_getBlockByNumber":
			var tag string
			_ = json.Unmarshal(req.Params[0], &tag)
			switch tag {
			case "safe":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      1,
					"result":  map[string]any{"number": "0xa"},
				})
			case "0x5":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      1,
					"result": map[string]any{
						"number":     "0x5",
						"hash":       "0x0000000000000000000000000000000000000000000000000000000000001111",
						"parentHash": "0x0000000000000000000000000000000000000000000000000000000000001110",
						"timestamp":  "0x64",
					},
				})
			default:
				w.WriteHeader(http.StatusBadRequest)
			}
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	c := NewEVMClient(srv.URL)
	head, err := c.SafeHead(t.Context())
	if err != nil {
		t.Fatalf("safe head error: %v", err)
	}
	if head != 10 {
		t.Fatalf("expected safe head 10, got %d", head)
	}
	block, err := c.BlockByNumber(t.Context(), 5)
	if err != nil {
		t.Fatalf("block fetch error: %v", err)
	}
	if block.Number != 5 || block.Timestamp != 100 {
		t.Fatalf("unexpected block parsed: %+v", block)
	}
}

func TestEVMClientRetriesOnTransientStatus(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if n == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"result":  map[string]any{"number": "0x2"},
		})
	}))
	defer srv.Close()

	c := NewEVMClient(srv.URL)
	head, err := c.SafeHead(t.Context())
	if err != nil {
		t.Fatalf("expected success after retry, got %v", err)
	}
	if head != 2 {
		t.Fatalf("expected head 2, got %d", head)
	}
	if atomic.LoadInt32(&calls) < 2 {
		t.Fatalf("expected at least 2 calls, got %d", calls)
	}
}

func TestEVMClientGetCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Method != "eth_getCode" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"result":  nil,
		})
	}))
	defer srv.Close()

	c := NewEVMClient(srv.URL)
	code, err := c.GetCode(context.Background(), "0x0000000000000000000000000000000000000001", "latest")
	if err != nil {
		t.Fatal(err)
	}
	if code != "" {
		t.Fatalf("expected empty code for null result, got %q", code)
	}
}

func TestEVMClientGetCodeBytecode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"result":  "0xFF",
		})
	}))
	defer srv.Close()

	c := NewEVMClient(srv.URL)
	code, err := c.GetCode(context.Background(), "0x0000000000000000000000000000000000000002", "latest")
	if err != nil {
		t.Fatal(err)
	}
	if code != "0xff" {
		t.Fatalf("expected lowercase 0xff, got %q", code)
	}
}
