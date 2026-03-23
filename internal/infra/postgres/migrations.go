package postgres

import (
	"context"

	"harvex/internal/store"
)

func Migrate(ctx context.Context, st *store.Store) error {
	return st.Migrate(ctx)
}
