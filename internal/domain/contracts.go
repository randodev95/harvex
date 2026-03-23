package domain

import "context"

type ChainReader interface {
	LatestHead(ctx context.Context) (uint64, error)
}

type CheckpointStore interface {
	ListCheckpointChainIDs(ctx context.Context) ([]int64, error)
	UpdateSafeHeadObserved(ctx context.Context, chainID int64, safe uint64) error
}

type SetupRPCSourceResolver interface {
	CandidatesForChain(chainID int64) []string
}
