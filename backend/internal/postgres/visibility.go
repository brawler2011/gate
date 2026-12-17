package postgres

import (
	"context"

	"github.com/brawler2011/gate/backend/internal/postgres/sqlc"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A window count has no carrier on an empty page. Read one row from the same
// snapshot only when the offset could have skipped visible rows.
func visiblePage[T any](ctx context.Context, pool *pgxpool.Pool, q *sqlc.Queries, offset int64, size int32,
	read func(*sqlc.Queries, int64, int32) ([]T, int64, error),
) ([]T, int32, error) {
	fetch := func(q *sqlc.Queries) ([]T, int32, error) {
		items, total, err := read(q, offset, size)
		if err == nil && len(items) == 0 && offset > 0 {
			_, total, err = read(q, 0, 1)
		}
		if err != nil {
			return nil, 0, dbError("read visible page", err)
		}
		return items, safeInt32(total), nil
	}
	if offset > 0 && pool != nil {
		type page struct {
			items []T
			total int32
		}
		res, err := readSnapshot(ctx, pool, func(q *sqlc.Queries) (page, error) {
			items, total, err := fetch(q)
			return page{items: items, total: total}, err
		})
		return res.items, res.total, err
	}
	return fetch(q)
}
