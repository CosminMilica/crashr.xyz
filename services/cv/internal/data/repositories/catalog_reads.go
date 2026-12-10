package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"

	"cv/internal/apperrors"
)

// CatalogRead is one catalog job ad the background reader asked Claude to read.
type CatalogRead struct {
	JobID   uuid.UUID
	At      time.Time
	Outcome string
	Kept    int
	Dropped int
}

// CatalogReads keeps the background reader's reads, for its daily cap.
type CatalogReads interface {
	// CatalogReadsSince counts the reads at or after since.
	CatalogReadsSince(ctx context.Context, since time.Time) (int, error)
	// RecordCatalogRead keeps a read and forgets those older than catalogReadsKept.
	RecordCatalogRead(ctx context.Context, read CatalogRead) error
}

const catalogReadsKept = 30 * 24 * time.Hour

func (r *PgCvRepository) CatalogReadsSince(ctx context.Context, since time.Time) (int, error) {
	var count int
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM catalog_reads WHERE read_at >= $1", since).Scan(&count); err != nil {
		return 0, apperrors.FromDatabase(err)
	}
	return count, nil
}

func (r *PgCvRepository) RecordCatalogRead(ctx context.Context, read CatalogRead) error {
	if _, err := r.pool.Exec(ctx, "DELETE FROM catalog_reads WHERE read_at < $1", read.At.Add(-catalogReadsKept)); err != nil {
		return apperrors.FromDatabase(err)
	}
	if _, err := r.pool.Exec(ctx, "INSERT INTO catalog_reads (job_id, read_at, outcome, kept, dropped) VALUES ($1, $2, $3, $4, $5)",
		read.JobID, read.At, read.Outcome, read.Kept, read.Dropped); err != nil {
		return apperrors.FromDatabase(err)
	}
	return nil
}
