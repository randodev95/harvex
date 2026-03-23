package rpc

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"rpc-indexer/internal/retry"
)

type EVMClient struct {
	url        string
	httpClient *http.Client
	retryCfg   retry.Config
}

func NewEVMClient(url string) *EVMClient {
	return &EVMClient{
		url:        url,
		httpClient: &http.Client{Timeout: 20 * time.Second},
		retryCfg: retry.Config{
			BaseDelay:  250 * time.Millisecond,
			MaxDelay:   4 * time.Second,
			MaxRetries: 4,
		},
	}
}

func (c *EVMClient) SafeHead(ctx context.Context) (uint64, error) {
	return c.headByTag(ctx, "safe")
}

func (c *EVMClient) LatestHead(ctx context.Context) (uint64, error) {
	return c.headByTag(ctx, "latest")
}

func (c *EVMClient) BlockByNumber(ctx context.Context, number uint64) (BlockHeader, error) {
	var out struct {
		Number     string `json:"number"`
		Hash       string `json:"hash"`
		ParentHash string `json:"parentHash"`
		Timestamp  string `json:"timestamp"`
	}
	err := c.call(ctx, "eth_getBlockByNumber", []any{toHex(number), false}, &out)
	if err != nil {
		return BlockHeader{}, err
	}
	n, err := hexToUint(out.Number)
	if err != nil {
		return BlockHeader{}, fmt.Errorf("parse block number: %w", err)
	}
	ts, err := hexToUint(out.Timestamp)
	if err != nil {
		return BlockHeader{}, fmt.Errorf("parse block timestamp: %w", err)
	}
	return BlockHeader{
		Number:     n,
		Hash:       strings.ToLower(out.Hash),
		ParentHash: strings.ToLower(out.ParentHash),
		Timestamp:  ts,
	}, nil
}

func (c *EVMClient) BlocksByNumber(ctx context.Context, numbers []uint64) ([]BlockHeader, error) {
	if len(numbers) == 0 {
		return nil, nil
	}
	payloads := make([]map[string]any, 0, len(numbers))
	for i, n := range numbers {
		payloads = append(payloads, map[string]any{
			"jsonrpc": "2.0",
			"id":      i + 1,
			"method":  "eth_getBlockByNumber",
			"params":  []any{toHex(n), false},
		})
	}
	body, err := json.Marshal(payloads)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("rpc batch status: %d", resp.StatusCode)
	}
	var envelopes []struct {
		ID     int `json:"id"`
		Result struct {
			Number     string `json:"number"`
			Hash       string `json:"hash"`
			ParentHash string `json:"parentHash"`
			Timestamp  string `json:"timestamp"`
		} `json:"result"`
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelopes); err != nil {
		return nil, err
	}
	byID := make(map[int]BlockHeader, len(envelopes))
	for _, env := range envelopes {
		if env.Error != nil {
			return nil, retry.PermanentError{Err: fmt.Errorf("rpc batch error code=%d msg=%s", env.Error.Code, env.Error.Message)}
		}
		n, err := hexToUint(env.Result.Number)
		if err != nil {
			return nil, fmt.Errorf("parse block number: %w", err)
		}
		ts, err := hexToUint(env.Result.Timestamp)
		if err != nil {
			return nil, fmt.Errorf("parse block timestamp: %w", err)
		}
		byID[env.ID] = BlockHeader{
			Number:     n,
			Hash:       strings.ToLower(env.Result.Hash),
			ParentHash: strings.ToLower(env.Result.ParentHash),
			Timestamp:  ts,
		}
	}
	out := make([]BlockHeader, 0, len(numbers))
	for i := range numbers {
		blk, ok := byID[i+1]
		if !ok {
			return nil, fmt.Errorf("missing block in batch response id=%d", i+1)
		}
		out = append(out, blk)
	}
	return out, nil
}

func (c *EVMClient) headByTag(ctx context.Context, tag string) (uint64, error) {
	var block struct {
		Number string `json:"number"`
	}
	if err := c.call(ctx, "eth_getBlockByNumber", []any{tag, false}, &block); err != nil {
		return 0, err
	}
	return hexToUint(block.Number)
}

// GetCode calls eth_getCode. A null or empty result is treated as empty bytecode (EOA).
func (c *EVMClient) GetCode(ctx context.Context, address, blockTag string) (string, error) {
	raw, err := c.callRaw(ctx, "eth_getCode", []any{address, blockTag})
	if err != nil {
		return "", err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", fmt.Errorf("decode getCode result: %w", err)
	}
	return strings.ToLower(s), nil
}

func (c *EVMClient) call(ctx context.Context, method string, params any, out any) error {
	raw, err := c.callRaw(ctx, method, params)
	if err != nil {
		return err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return fmt.Errorf("empty result for %s", method)
	}
	return json.Unmarshal(raw, out)
}

func (c *EVMClient) callRaw(ctx context.Context, method string, params any) (json.RawMessage, error) {
	var result json.RawMessage
	err := retry.Do(ctx, c.retryCfg, func() error {
		payload := map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  method,
			"params":  params,
		}
		body, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.httpClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			return err
		}
		if resp.StatusCode >= 500 || resp.StatusCode == 429 {
			return fmt.Errorf("transient rpc status: %d", resp.StatusCode)
		}
		if resp.StatusCode >= 400 {
			return retry.PermanentError{Err: fmt.Errorf("rpc status: %d body=%s", resp.StatusCode, string(data))}
		}
		var envelope struct {
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(data, &envelope); err != nil {
			return err
		}
		if envelope.Error != nil {
			if envelope.Error.Code >= -32099 && envelope.Error.Code <= -32000 {
				return fmt.Errorf("transient rpc error code=%d msg=%s", envelope.Error.Code, envelope.Error.Message)
			}
			return retry.PermanentError{Err: fmt.Errorf("rpc error code=%d msg=%s", envelope.Error.Code, envelope.Error.Message)}
		}
		result = envelope.Result
		return nil
	})
	return result, err
}

func hexToUint(v string) (uint64, error) {
	v = strings.TrimPrefix(v, "0x")
	if v == "" {
		return 0, nil
	}
	return strconv.ParseUint(v, 16, 64)
}

func toHex(v uint64) string {
	if v == 0 {
		return "0x0"
	}
	buf := make([]byte, 8)
	for i := 7; i >= 0; i-- {
		buf[i] = byte(v & 0xff)
		v >>= 8
	}
	return "0x" + strings.TrimLeft(hex.EncodeToString(buf), "0")
}
