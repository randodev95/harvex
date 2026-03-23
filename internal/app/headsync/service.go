package headsync

import (
	"context"
	"fmt"
	"io"

	"rpc-indexer/internal/domain"
	"rpc-indexer/internal/rpc"
)

type RPCFactory func(endpoint string) domain.ChainReader

type Service struct {
	Store      domain.CheckpointStore
	Out        io.Writer
	RPCFactory RPCFactory
}

func New(store domain.CheckpointStore, out io.Writer) *Service {
	return &Service{
		Store: store,
		Out:   out,
		RPCFactory: func(endpoint string) domain.ChainReader {
			return rpc.NewEVMClient(endpoint)
		},
	}
}

func (s *Service) SyncLatestHeads(ctx context.Context, candidatesByChain map[int64][]string) (int, int, error) {
	chainIDs, err := s.Store.ListCheckpointChainIDs(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("list checkpoints: %w", err)
	}
	if len(chainIDs) == 0 {
		_, _ = fmt.Fprintln(s.Out, "no checkpoints found; nothing to sync")
		return 0, 0, nil
	}
	updated := 0
	for _, chainID := range chainIDs {
		candidates := candidatesByChain[chainID]
		if len(candidates) == 0 {
			_, _ = fmt.Fprintf(s.Out, "chain_id=%d skipped (no rpc candidates configured)\n", chainID)
			continue
		}
		var lastErr error
		for _, endpoint := range candidates {
			head, err := s.RPCFactory(endpoint).LatestHead(ctx)
			if err != nil {
				lastErr = err
				continue
			}
			if err := s.Store.UpdateSafeHeadObserved(ctx, chainID, head); err != nil {
				return updated, len(chainIDs), fmt.Errorf("update checkpoint chain_id=%d: %w", chainID, err)
			}
			_, _ = fmt.Fprintf(s.Out, "chain_id=%d latest_block=%d rpc=%s\n", chainID, head, endpoint)
			updated++
			lastErr = nil
			break
		}
		if lastErr != nil {
			_, _ = fmt.Fprintf(s.Out, "chain_id=%d failed (%v)\n", chainID, lastErr)
		}
	}
	return updated, len(chainIDs), nil
}
