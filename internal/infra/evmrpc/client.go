package evmrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"rpc-indexer/internal/retry"
	"time"
)

const maxRPCResponseBytes = 16 << 20 // 16 MiB

type Client struct {
	URL        string
	HTTPClient *http.Client
}

type batchRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  []any  `json:"params"`
}

type batchResponse struct {
	ID     int             `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  any             `json:"error"`
}

func New(url string) *Client {
	return &Client{
		URL:        url,
		HTTPClient: &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *Client) CallString(ctx context.Context, method string, params []any) (string, error) {
	var out struct {
		Result string `json:"result"`
		Error  any    `json:"error"`
	}
	if err := c.call(ctx, method, params, &out); err != nil {
		return "", err
	}
	if out.Error != nil {
		return "", fmt.Errorf("rpc method failed: %s", method)
	}
	return out.Result, nil
}

func (c *Client) CallObject(ctx context.Context, method string, params []any) (map[string]any, error) {
	var out struct {
		Result map[string]any `json:"result"`
		Error  any            `json:"error"`
	}
	if err := c.call(ctx, method, params, &out); err != nil {
		return nil, err
	}
	if out.Error != nil {
		return nil, fmt.Errorf("rpc method failed: %s", method)
	}
	return out.Result, nil
}

func (c *Client) CallArray(ctx context.Context, method string, params []any) ([]map[string]any, error) {
	var out struct {
		Result []map[string]any `json:"result"`
		Error  any              `json:"error"`
	}
	if err := c.call(ctx, method, params, &out); err != nil {
		return nil, err
	}
	if out.Error != nil {
		return nil, fmt.Errorf("rpc method failed: %s", method)
	}
	return out.Result, nil
}

func (c *Client) BatchCallObjects(ctx context.Context, method string, paramsList [][]any, batchSize int) ([]map[string]any, error) {
	if len(paramsList) == 0 {
		return nil, nil
	}
	if batchSize <= 0 {
		batchSize = 32
	}
	out := make([]map[string]any, 0, len(paramsList))
	for start := 0; start < len(paramsList); start += batchSize {
		end := start + batchSize
		if end > len(paramsList) {
			end = len(paramsList)
		}
		chunk, err := c.batchCallObjectsOnce(ctx, method, paramsList[start:end], start)
		if err != nil {
			return nil, err
		}
		out = append(out, chunk...)
	}
	return out, nil
}

func (c *Client) call(ctx context.Context, method string, params []any, out any) error {
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return fmt.Errorf("transient rpc status: %d", resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		return retry.PermanentError{Err: fmt.Errorf("rpc status: %d", resp.StatusCode)}
	}
	limitedBody := io.LimitReader(resp.Body, maxRPCResponseBytes)
	return json.NewDecoder(limitedBody).Decode(out)
}

func (c *Client) batchCallObjectsOnce(ctx context.Context, method string, paramsList [][]any, idOffset int) ([]map[string]any, error) {
	reqs := make([]batchRequest, 0, len(paramsList))
	for i, params := range paramsList {
		reqs = append(reqs, batchRequest{
			JSONRPC: "2.0",
			ID:      idOffset + i + 1,
			Method:  method,
			Params:  params,
		})
	}
	body, err := json.Marshal(reqs)
	if err != nil {
		return nil, err
	}
	var responses []batchResponse
	err = retry.Do(ctx, retry.Config{
		BaseDelay:  200 * time.Millisecond,
		MaxDelay:   2 * time.Second,
		MaxRetries: 3,
	}, func() error {
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
		if reqErr != nil {
			return reqErr
		}
		req.Header.Set("Content-Type", "application/json")
		resp, doErr := c.HTTPClient.Do(req)
		if doErr != nil {
			return doErr
		}
		defer resp.Body.Close()
		limitedBody := io.LimitReader(resp.Body, maxRPCResponseBytes)
		data, readErr := io.ReadAll(limitedBody)
		if readErr != nil {
			return readErr
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			return fmt.Errorf("transient batch rpc status: %d", resp.StatusCode)
		}
		if resp.StatusCode >= 400 {
			return retry.PermanentError{Err: fmt.Errorf("batch rpc status: %d", resp.StatusCode)}
		}
		if unmarshalErr := json.Unmarshal(data, &responses); unmarshalErr != nil {
			return unmarshalErr
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	indexByID := make(map[int]map[string]any, len(responses))
	for _, resp := range responses {
		if resp.Error != nil {
			return nil, fmt.Errorf("rpc method failed: %s", method)
		}
		var obj map[string]any
		if err := json.Unmarshal(resp.Result, &obj); err != nil {
			return nil, err
		}
		indexByID[resp.ID] = obj
	}
	out := make([]map[string]any, 0, len(paramsList))
	for i := range paramsList {
		id := idOffset + i + 1
		obj, ok := indexByID[id]
		if !ok {
			return nil, fmt.Errorf("missing batch response id=%d", id)
		}
		out = append(out, obj)
	}
	return out, nil
}
