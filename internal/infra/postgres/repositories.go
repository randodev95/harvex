package postgres

import (
	"context"

	"rpc-indexer/internal/rpc"
	"rpc-indexer/internal/store"
)

type CheckpointsRepo struct {
	Store *store.Store
}

func (r CheckpointsRepo) EnsureCheckpoint(ctx context.Context, chainID int64) error {
	return r.Store.EnsureCheckpoint(ctx, chainID)
}

func (r CheckpointsRepo) ListCheckpointChainIDs(ctx context.Context) ([]int64, error) {
	return r.Store.ListCheckpointChainIDs(ctx)
}

func (r CheckpointsRepo) UpdateSafeHeadObserved(ctx context.Context, chainID int64, safe uint64) error {
	return r.Store.UpdateSafeHeadObserved(ctx, chainID, safe)
}

func (r CheckpointsRepo) PersistRangeAndAdvance(ctx context.Context, chainID int64, from, to uint64, blocks []rpc.BlockHeader) error {
	return r.Store.PersistRangeAndAdvance(ctx, chainID, from, to, blocks)
}

func (r CheckpointsRepo) Rewind(ctx context.Context, chainID int64, rewindTo uint64) error {
	return r.Store.Rewind(ctx, chainID, rewindTo)
}

type SetupRepo struct {
	Store *store.Store
}

func (r SetupRepo) UpsertSetupSource(ctx context.Context, src store.SetupSource) error {
	return r.Store.UpsertSetupSource(ctx, src)
}

func (r SetupRepo) GetSetupSource(ctx context.Context) (store.SetupSource, error) {
	return r.Store.GetSetupSource(ctx)
}

func (r SetupRepo) UpsertTrackedAddress(ctx context.Context, item store.TrackedAddress) error {
	return r.Store.UpsertTrackedAddress(ctx, item)
}

func (r SetupRepo) ListTrackedAddresses(ctx context.Context) ([]store.TrackedAddress, error) {
	return r.Store.ListTrackedAddresses(ctx)
}
