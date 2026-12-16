package postgres

import (
	"context"

	"github.com/brawler2011/gate/backend/internal/postgres/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A window count has no carrier on an empty page. Read one row from the same
// snapshot only when the offset could have skipped visible rows.
func visiblePage[T any](ctx context.Context, pool *pgxpool.Pool, q *sqlc.Queries, offset int64, size int32,
	read func(*sqlc.Queries, int64, int32) ([]T, int64, error),
) ([]T, int32, error) {
	if offset > 0 && pool != nil {
		tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
		if err != nil {
			return nil, 0, dbError("begin page", err)
		}
		defer rollback(ctx, tx)
		q = sqlc.New(tx)
	}
	items, total, err := read(q, offset, size)
	if err == nil && len(items) == 0 && offset > 0 {
		_, total, err = read(q, 0, 1)
	}
	if err != nil {
		return nil, 0, dbError("read visible page", err)
	}
	return items, safeInt32(total), nil
}
