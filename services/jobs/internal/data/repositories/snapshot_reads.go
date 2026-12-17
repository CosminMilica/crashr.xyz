package repositories

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ConsistentReads opens read-only REPEATABLE READ transactions on the pool, so every query of one call reads the same
// snapshot; GET /insights's counts agree with each other through it.
type ConsistentReads struct {
	Pool *pgxpool.Pool
}

func (c ConsistentReads) Begin(ctx context.Context) (pgx.Tx, error) {
	return c.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
}
