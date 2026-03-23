package postgres

import (
	"context"

	"rpc-indexer/internal/store"
)

func Migrate(ctx context.Context, st *store.Store) error {
	return st.Migrate(ctx)
}
