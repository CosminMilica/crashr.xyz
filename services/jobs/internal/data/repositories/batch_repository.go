package repositories

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"jobs/internal/apperrors"
	"jobs/internal/identity"
	"jobs/internal/models"
)

// ErrBatchRunning refuses a new batch while the person's batch still has links to read.
var ErrBatchRunning = errors.New("a batch is running")

// BatchRepository keeps each person's latest batch of job links.
type BatchRepository interface {
	// Start replaces the person's finished batch with one of urls, queued in order; ErrBatchRunning while one runs.
	Start(ctx context.Context, ident identity.IdentityContext, urls []string) (*models.Batch, error)
	// Latest is the person's batch, links by position; nil when there is none.
	Latest(ctx context.Context, ident identity.IdentityContext) (*models.Batch, error)
	// Clear deletes the person's batch.
	Clear(ctx context.Context, ident identity.IdentityContext) error
	// Next moves the batch's first queued link to reading and returns it; nil when none is queued.
	Next(ctx context.Context, ident identity.IdentityContext, batchID uuid.UUID) (*models.BatchLink, error)
	// Reading reports whether the link is still being read: false once its batch is cleared.
	Reading(ctx context.Context, ident identity.IdentityContext, batchID uuid.UUID, position int) (bool, error)
	// Finish records a link's outcome, and finishes the batch with its last link; a cleared batch is left alone.
	Finish(ctx context.Context, ident identity.IdentityContext, batchID uuid.UUID, link models.BatchLink) error
	// KnownJob is the job the person sees (catalog or their own) with the link, by LinkKey; nil when there is none.
	KnownJob(ctx context.Context, ident identity.IdentityContext, link string) (*uuid.UUID, error)
	// Recover puts the links left reading back in the queue and returns the unfinished batches of every person.
	Recover(ctx context.Context) ([]UnfinishedBatch, error)
}

// UnfinishedBatch is a batch with links still queued, and who started it.
type UnfinishedBatch struct {
	Owner identity.IdentityContext
	ID    uuid.UUID
}

// linkKey is the SQL of LinkKey.
const linkKey = "rtrim(split_part(url, '#', 1), '/')"

// PgBatchRepository is the PostgreSQL implementation.
type PgBatchRepository struct {
	scope Scope
}

func NewPgBatchRepository(pool *pgxpool.Pool) *PgBatchRepository {
	return &PgBatchRepository{scope: func(_ context.Context, _ identity.IdentityContext, fn func(DBTX) error) error {
		return fn(pool)
	}}
}

// WithScope returns a copy whose queries run through scope.
func (r *PgBatchRepository) WithScope(scope Scope) *PgBatchRepository {
	scoped := *r
	scoped.scope = scope
	return &scoped
}

func (r *PgBatchRepository) run(ctx context.Context, ident identity.IdentityContext, fn func(DBTX) error) error {
	if err := r.scope(ctx, ident, fn); err != nil {
		if errors.Is(err, ErrBatchRunning) {
			return err
		}
		return apperrors.FromDatabase(err)
	}
	return nil
}

func (r *PgBatchRepository) Start(ctx context.Context, ident identity.IdentityContext, urls []string) (*models.Batch, error) {
	batch := &models.Batch{ID: uuid.New(), Links: make([]models.BatchLink, len(urls))}
	err := r.run(ctx, ident, func(db DBTX) error {
		if _, err := db.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('link_batches:' || $1::text, 0))", ident.TenantID); err != nil {
			return err
		}
		var running bool
		if err := db.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM batch_links WHERE customer_id = $1 AND status IN ('queued', 'reading'))",
			ident.TenantID).Scan(&running); err != nil {
			return err
		}
		if running {
			return ErrBatchRunning
		}
		if _, err := db.Exec(ctx, "DELETE FROM link_batches WHERE customer_id = $1", ident.TenantID); err != nil {
			return err
		}
		if err := db.QueryRow(ctx, "INSERT INTO link_batches (customer_id, subject, id) VALUES ($1, $2, $3) RETURNING created_at",
			ident.TenantID, ident.Subject, batch.ID).Scan(&batch.CreatedAt); err != nil {
			return err
		}
		_, err := db.Exec(ctx, "INSERT INTO batch_links (customer_id, batch_id, position, url) "+
			"SELECT $1, $2, u.ordinality - 1, u.url FROM unnest($3::text[]) WITH ORDINALITY AS u(url, ordinality)",
			ident.TenantID, batch.ID, urls)
		return err
	})
	if err != nil {
		return nil, err
	}
	for i, link := range urls {
		batch.Links[i] = models.BatchLink{Position: i, URL: link, Status: models.LinkQueued}
	}
	batch.Tally()
	return batch, nil
}

func (r *PgBatchRepository) Latest(ctx context.Context, ident identity.IdentityContext) (*models.Batch, error) {
	var batch *models.Batch
	err := r.run(ctx, ident, func(db DBTX) error {
		// One statement, so finished_at and the links come from the same snapshot.
		rows, err := db.Query(ctx, "SELECT b.id, b.created_at, b.finished_at, l.position, l.url, l.status, l.reason, l.job_id "+
			"FROM (SELECT id, created_at, finished_at FROM link_batches WHERE customer_id = $1 ORDER BY created_at DESC, id LIMIT 1) b "+
			"LEFT JOIN batch_links l ON l.customer_id = $1 AND l.batch_id = b.id ORDER BY l.position", ident.TenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		var found *models.Batch
		for rows.Next() {
			var row models.Batch
			var position *int
			var url, status *string
			link := models.BatchLink{}
			if err := rows.Scan(&row.ID, &row.CreatedAt, &row.FinishedAt, &position, &url, &status, &link.Reason, &link.JobID); err != nil {
				return err
			}
			if found == nil {
				row.Links = []models.BatchLink{}
				found = &row
			}
			if position != nil {
				link.Position, link.URL, link.Status = *position, *url, *status
				found.Links = append(found.Links, link)
			}
		}
		if err := rows.Err(); err != nil || found == nil {
			return err
		}
		found.Tally()
		batch = found
		return nil
	})
	return batch, err
}

func (r *PgBatchRepository) Clear(ctx context.Context, ident identity.IdentityContext) error {
	return r.run(ctx, ident, func(db DBTX) error {
		_, err := db.Exec(ctx, "DELETE FROM link_batches WHERE customer_id = $1", ident.TenantID)
		return err
	})
}

func (r *PgBatchRepository) Next(ctx context.Context, ident identity.IdentityContext, batchID uuid.UUID) (*models.BatchLink, error) {
	var link *models.BatchLink
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, "UPDATE batch_links SET status = 'reading', updated_at = NOW() "+
			"WHERE customer_id = $1 AND batch_id = $2 AND position = (SELECT position FROM batch_links "+
			"WHERE customer_id = $1 AND batch_id = $2 AND status = 'queued' ORDER BY position LIMIT 1 FOR UPDATE SKIP LOCKED) "+
			"RETURNING position, url, status, reason, job_id", ident.TenantID, batchID)
		if err != nil {
			return err
		}
		found, err := pgx.CollectExactlyOneRow(rows, scanBatchLink)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		link = &found
		return err
	})
	return link, err
}

func (r *PgBatchRepository) Reading(ctx context.Context, ident identity.IdentityContext, batchID uuid.UUID, position int) (bool, error) {
	reading := false
	err := r.run(ctx, ident, func(db DBTX) error {
		return db.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM batch_links WHERE customer_id = $1 AND batch_id = $2 "+
			"AND position = $3 AND status = 'reading')", ident.TenantID, batchID, position).Scan(&reading)
	})
	return reading, err
}

// Finish locks the batch first, so the last two links finishing at once still finish it.
func (r *PgBatchRepository) Finish(ctx context.Context, ident identity.IdentityContext, batchID uuid.UUID, link models.BatchLink) error {
	return r.run(ctx, ident, func(db DBTX) error {
		if _, err := db.Exec(ctx, "SELECT 1 FROM link_batches WHERE customer_id = $1 AND id = $2 FOR UPDATE", ident.TenantID, batchID); err != nil {
			return err
		}
		if _, err := db.Exec(ctx, "UPDATE batch_links SET status = $4, reason = $5, job_id = $6, updated_at = NOW() "+
			"WHERE customer_id = $1 AND batch_id = $2 AND position = $3 AND status = 'reading'",
			ident.TenantID, batchID, link.Position, link.Status, link.Reason, link.JobID); err != nil {
			return err
		}
		_, err := db.Exec(ctx, "UPDATE link_batches SET finished_at = NOW() WHERE customer_id = $1 AND id = $2 AND finished_at IS NULL "+
			"AND NOT EXISTS (SELECT 1 FROM batch_links WHERE customer_id = $1 AND batch_id = $2 AND status IN ('queued', 'reading'))",
			ident.TenantID, batchID)
		return err
	})
}

func (r *PgBatchRepository) KnownJob(ctx context.Context, ident identity.IdentityContext, link string) (*uuid.UUID, error) {
	var id *uuid.UUID
	err := r.run(ctx, ident, func(db DBTX) error {
		var found uuid.UUID
		err := db.QueryRow(ctx, "SELECT id FROM jobs WHERE "+visible+" AND "+linkKey+" = $2 "+
			"ORDER BY closed_at IS NOT NULL, created_at DESC, id LIMIT 1", ident.TenantID, link).Scan(&found)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		id = &found
		return err
	})
	return id, err
}

func (r *PgBatchRepository) Recover(ctx context.Context) ([]UnfinishedBatch, error) {
	var batches []UnfinishedBatch
	err := r.run(ctx, identity.IdentityContext{}, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT customer_id, subject, id FROM link_batches_recover()")
		if err != nil {
			return err
		}
		batches, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (UnfinishedBatch, error) {
			var batch UnfinishedBatch
			err := row.Scan(&batch.Owner.TenantID, &batch.Owner.Subject, &batch.ID)
			return batch, err
		})
		return err
	})
	return nonNil(batches), err
}

func scanBatchLink(row pgx.CollectableRow) (models.BatchLink, error) {
	var link models.BatchLink
	err := row.Scan(&link.Position, &link.URL, &link.Status, &link.Reason, &link.JobID)
	return link, err
}
