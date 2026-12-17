// Package repositories holds the persistence contracts and their pgx implementations. Every query is tenant-scoped.
package repositories

import (
	"cmp"
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"agents/internal/apperrors"
	"agents/internal/identity"
	"agents/internal/models"
)

// RunRepository keeps the record of every run.
type RunRepository interface {
	Record(ctx context.Context, ident identity.IdentityContext, run models.Run) error
	Recent(ctx context.Context, ident identity.IdentityContext, limit int) ([]models.Run, error)
}

// DBTX is the query surface shared by *pgxpool.Pool and pgx.Tx.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Scope runs fn with the connection a caller's queries use. NewPgRunRepository runs fn on the pool; a scope may
// instead open a transaction bound to the caller, as database.multitenancy=shared_rls does.
type Scope func(ctx context.Context, ident identity.IdentityContext, fn func(DBTX) error) error

// PgRunRepository is the PostgreSQL implementation.
type PgRunRepository struct {
	scope Scope
}

func NewPgRunRepository(pool *pgxpool.Pool) *PgRunRepository {
	return &PgRunRepository{scope: func(_ context.Context, _ identity.IdentityContext, fn func(DBTX) error) error {
		return fn(pool)
	}}
}

// WithScope returns a copy whose queries run through scope.
func (r *PgRunRepository) WithScope(scope Scope) *PgRunRepository {
	scoped := *r
	scoped.scope = scope
	return &scoped
}

func (r *PgRunRepository) Record(ctx context.Context, ident identity.IdentityContext, run models.Run) error {
	run.Provider = cmp.Or(run.Provider, models.ProviderClaude)
	return r.run(ctx, ident, func(db DBTX) error {
		if err := bindService(ctx, db, ident); err != nil {
			return err
		}
		_, err := db.Exec(ctx, `INSERT INTO runs (customer_id, caller, task, provider, model, outcome, duration_ms) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			ident.TenantID, run.Caller, run.Task, run.Provider, run.Model, run.Outcome, run.DurationMS)
		return err
	})
}

func (r *PgRunRepository) Recent(ctx context.Context, ident identity.IdentityContext, limit int) ([]models.Run, error) {
	runs := []models.Run{}
	err := r.run(ctx, ident, func(db DBTX) error {
		if err := bindService(ctx, db, ident); err != nil {
			return err
		}
		rows, err := db.Query(ctx, `SELECT id, caller, task, provider, model, outcome, duration_ms, created_at FROM runs
			WHERE customer_id = $1 ORDER BY created_at DESC LIMIT $2`, ident.TenantID, limit)
		if err != nil {
			return err
		}
		runs, err = pgx.CollectRows(rows, pgx.RowToStructByPos[models.Run])
		return err
	})
	return runs, err
}

func (r *PgRunRepository) run(ctx context.Context, ident identity.IdentityContext, fn func(DBTX) error) error {
	if err := r.scope(ctx, ident, fn); err != nil {
		return apperrors.FromDatabase(err)
	}
	return nil
}

// bindService binds a service caller without a tenant (the cv catalog reader) to the nil tenant for the transaction,
// which the tenant scope leaves unbound, so its runs are recorded and only nil-tenant callers see them.
func bindService(ctx context.Context, db DBTX, ident identity.IdentityContext) error {
	if ident.TenantID != uuid.Nil {
		return nil
	}
	_, err := db.Exec(ctx, `SELECT set_config('app.current_tenant', $1, true)`, uuid.Nil.String())
	return err
}
