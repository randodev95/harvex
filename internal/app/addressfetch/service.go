package addressfetch

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"rpc-indexer/internal/infra/evmrpc"
)

type Output struct {
	Address         string            `json:"address"`
	RPCURL          string            `json:"rpc_url"`
	ChainID         int64             `json:"chain_id"`
	FromBlock       uint64            `json:"from_block"`
	ToBlock         uint64            `json:"to_block"`
	Limit           int               `json:"limit"`
	IncludeInternal bool              `json:"include_internal"`
	Transactions    []map[string]any  `json:"transactions"`
	Logs            []map[string]any  `json:"logs"`
	InternalCalls   []map[string]any  `json:"internal_calls,omitempty"`
	Meta            map[string]int    `json:"meta"`
	Errors          map[string]string `json:"errors,omitempty"`
	GeneratedAt     string            `json:"generated_at"`
}

type Service struct {
	client              *evmrpc.Client
	txFetchWorkers      int
	traceFetchWorkers   int
	blockBatchRPCSize   int
}

func New(rpcURL string) *Service {
	return &Service{
		client:            evmrpc.New(rpcURL),
		txFetchWorkers:    6,
		traceFetchWorkers: 4,
		blockBatchRPCSize: 32,
	}
}

func (s *Service) Fetch(ctx context.Context, chainID int64, address string, limit int, includeInternal bool) (Output, error) {
	latest, err := s.getUintHex(ctx, "eth_blockNumber", []any{})
	if err != nil {
		return Output{}, fmt.Errorf("fetch latest block: %w", err)
	}
	from := uint64(0)
	if latest >= uint64(limit) {
		from = latest - uint64(limit) + 1
	}
	errorsByType := map[string]string{}
	transactions := []map[string]any{}
	logs := []map[string]any{}
	var txErr error
	var logsErr error
	var mu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		txs, err := s.fetchAddressTransactions(ctx, address, from, latest, limit)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			txErr = err
			errorsByType["transactions"] = err.Error()
			return
		}
		transactions = txs
	}()
	go func() {
		defer wg.Done()
		ls, err := s.fetchAddressLogs(ctx, from, latest, address, limit)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			logsErr = err
			errorsByType["logs"] = err.Error()
			return
		}
		logs = ls
	}()
	wg.Wait()
	if txErr != nil && transactions == nil {
		transactions = []map[string]any{}
	}
	if logsErr != nil && logs == nil {
		logs = []map[string]any{}
	}
	internalCalls := []map[string]any{}
	if includeInternal {
		ics, icErr := s.fetchInternalCalls(ctx, transactions, address, limit)
		if icErr != nil {
			errorsByType["internal_calls"] = icErr.Error()
		} else {
			internalCalls = ics
		}
	}
	if transactions == nil {
		transactions = []map[string]any{}
	}
	if logs == nil {
		logs = []map[string]any{}
	}
	if includeInternal && internalCalls == nil {
		internalCalls = []map[string]any{}
	}
	attempted := 2
	if includeInternal {
		attempted++
	}
	if len(errorsByType) == attempted {
		return Output{}, fmt.Errorf("all fetch types failed: %+v", errorsByType)
	}
	return Output{
		Address:         address,
		RPCURL:          s.client.URL,
		ChainID:         chainID,
		FromBlock:       from,
		ToBlock:         latest,
		Limit:           limit,
		IncludeInternal: includeInternal,
		Transactions:    transactions,
		Logs:            logs,
		InternalCalls:   internalCalls,
		Meta: map[string]int{
			"transactions_count":    len(transactions),
			"logs_count":            len(logs),
			"internal_calls_count":  len(internalCalls),
			"fetch_types_attempted": attempted,
			"fetch_types_failed":    len(errorsByType),
		},
		Errors:      errorsByType,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (s *Service) fetchAddressTransactions(ctx context.Context, address string, from, to uint64, limit int) ([]map[string]any, error) {
	if from > to {
		return []map[string]any{}, nil
	}
	numbers := make([]uint64, 0, int(to-from)+1)
	for n := from; n <= to; n++ {
		numbers = append(numbers, n)
	}
	workers := s.txFetchWorkers
	if workers <= 0 {
		workers = 1
	}
	if workers > len(numbers) {
		workers = len(numbers)
	}
	type batchResult struct {
		blocks []map[string]any
		err    error
	}
	workCh := make(chan []uint64, len(numbers))
	resultCh := make(chan batchResult, len(numbers))
	for i := 0; i < len(numbers); i += s.blockBatchRPCSize {
		end := i + s.blockBatchRPCSize
		if end > len(numbers) {
			end = len(numbers)
		}
		workCh <- numbers[i:end]
	}
	close(workCh)

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for chunk := range workCh {
				params := make([][]any, 0, len(chunk))
				for _, n := range chunk {
					params = append(params, []any{toHex(n), true})
				}
				blocks, err := s.client.BatchCallObjects(ctx, "eth_getBlockByNumber", params, s.blockBatchRPCSize)
				resultCh <- batchResult{blocks: blocks, err: err}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(resultCh)
	}()

	blockByNum := make(map[uint64]map[string]any, len(numbers))
	for res := range resultCh {
		if res.err != nil {
			return nil, res.err
		}
		for _, block := range res.blocks {
			blockNum, err := parseHexUintFromAny(block["number"])
			if err != nil {
				return nil, err
			}
			blockByNum[blockNum] = block
		}
	}

	out := make([]map[string]any, 0, limit)
	ordered := make([]uint64, 0, len(blockByNum))
	for n := range blockByNum {
		ordered = append(ordered, n)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	for _, n := range ordered {
		block := blockByNum[n]
		txsRaw, ok := block["transactions"].([]any)
		if !ok {
			continue
		}
		for _, txRaw := range txsRaw {
			tx, ok := txRaw.(map[string]any)
			if !ok {
				continue
			}
			fromAddr, _ := tx["from"].(string)
			toAddr, _ := tx["to"].(string)
			if strings.EqualFold(fromAddr, address) || strings.EqualFold(toAddr, address) {
				out = append(out, tx)
				if len(out) >= limit {
					return out, nil
				}
			}
		}
	}
	return out, nil
}

func (s *Service) fetchAddressLogs(ctx context.Context, from, to uint64, address string, limit int) ([]map[string]any, error) {
	result, err := s.client.CallArray(ctx, "eth_getLogs", []any{map[string]any{
		"fromBlock": toHex(from),
		"toBlock":   toHex(to),
		"address":   address,
	}})
	if err != nil {
		return nil, err
	}
	if len(result) > limit {
		return result[:limit], nil
	}
	return result, nil
}

func (s *Service) fetchInternalCalls(ctx context.Context, txs []map[string]any, address string, limit int) ([]map[string]any, error) {
	out := make([]map[string]any, 0, limit)
	lowerAddress := strings.ToLower(address)
	var lastErr error
	type traceResult struct {
		index  int
		traces []map[string]any
		err    error
	}
	type traceTask struct {
		index  int
		txHash string
	}
	tasks := make([]traceTask, 0, len(txs))
	for i, tx := range txs {
		txHash, _ := tx["hash"].(string)
		if txHash != "" {
			tasks = append(tasks, traceTask{index: i, txHash: txHash})
		}
	}
	workCh := make(chan traceTask, len(tasks))
	resultCh := make(chan traceResult, len(tasks))
	for _, t := range tasks {
		workCh <- t
	}
	close(workCh)
	workers := s.traceFetchWorkers
	if workers <= 0 {
		workers = 1
	}
	if workers > len(tasks) {
		workers = len(tasks)
	}
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for task := range workCh {
				traces, err := s.traceTransaction(ctx, task.txHash)
				resultCh <- traceResult{index: task.index, traces: traces, err: err}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(resultCh)
	}()
	byIndex := make(map[int][]map[string]any, len(tasks))
	for res := range resultCh {
		if res.err != nil {
			lastErr = res.err
			continue
		}
		byIndex[res.index] = res.traces
	}
	indexes := make([]int, 0, len(byIndex))
	for i := range byIndex {
		indexes = append(indexes, i)
	}
	sort.Ints(indexes)
	for _, idx := range indexes {
		for _, tr := range byIndex[idx] {
			if traceMentionsAddress(tr, lowerAddress) {
				out = append(out, tr)
				if len(out) >= limit {
					return out, nil
				}
			}
		}
	}
	if len(out) == 0 && lastErr != nil {
		return nil, fmt.Errorf("trace endpoints unavailable or no trace data: %w", lastErr)
	}
	return out, nil
}

func (s *Service) traceTransaction(ctx context.Context, txHash string) ([]map[string]any, error) {
	if result, err := s.client.CallArray(ctx, "trace_transaction", []any{txHash}); err == nil {
		return result, nil
	}
	debugRes, err := s.client.CallObject(ctx, "debug_traceTransaction", []any{txHash, map[string]any{}})
	if err != nil {
		return nil, err
	}
	return flattenDebugTrace(txHash, debugRes), nil
}

func flattenDebugTrace(txHash string, trace map[string]any) []map[string]any {
	var out []map[string]any
	var walk func(node map[string]any, depth int)
	walk = func(node map[string]any, depth int) {
		entry := map[string]any{
			"tx_hash": txHash,
			"type":    "call",
			"depth":   depth,
		}
		for _, key := range []string{"type", "from", "to", "value", "input", "output", "gas", "gasUsed", "error"} {
			if v, ok := node[key]; ok {
				entry[key] = v
			}
		}
		out = append(out, entry)
		callsRaw, ok := node["calls"].([]any)
		if !ok {
			return
		}
		for _, c := range callsRaw {
			child, ok := c.(map[string]any)
			if !ok {
				continue
			}
			walk(child, depth+1)
		}
	}
	walk(trace, 0)
	return out
}

func traceMentionsAddress(trace map[string]any, lowerAddress string) bool {
	for _, k := range []string{"from", "to"} {
		v, ok := trace[k].(string)
		if ok && strings.ToLower(v) == lowerAddress {
			return true
		}
	}
	action, ok := trace["action"].(map[string]any)
	if ok {
		for _, k := range []string{"from", "to"} {
			v, ok := action[k].(string)
			if ok && strings.ToLower(v) == lowerAddress {
				return true
			}
		}
	}
	return false
}

func (s *Service) getUintHex(ctx context.Context, method string, params []any) (uint64, error) {
	result, err := s.client.CallString(ctx, method, params)
	if err != nil {
		return 0, err
	}
	v := strings.TrimPrefix(result, "0x")
	if v == "" {
		return 0, nil
	}
	return strconv.ParseUint(v, 16, 64)
}

func toHex(v uint64) string {
	if v == 0 {
		return "0x0"
	}
	return fmt.Sprintf("0x%x", v)
}

func parseHexUintFromAny(raw any) (uint64, error) {
	s, ok := raw.(string)
	if !ok {
		return 0, fmt.Errorf("expected hex string value")
	}
	s = strings.TrimPrefix(s, "0x")
	if s == "" {
		return 0, nil
	}
	return strconv.ParseUint(s, 16, 64)
}
