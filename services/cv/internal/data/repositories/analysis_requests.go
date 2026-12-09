package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"

	"cv/internal/identity"
)

// AnalysisRequests counts the analyses each person asked Claude for.
type AnalysisRequests interface {
	// RequestAnalysis records a request at now, unless the person made limit requests within window before it: then it
	// records nothing and returns when the oldest of them leaves the window.
	RequestAnalysis(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, now time.Time, limit int,
		window time.Duration) (bool, time.Time, error)
}

func (r *PgCvRepository) RequestAnalysis(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, now time.Time,
	limit int, window time.Duration) (bool, time.Time, error) {
	allowed, until := false, time.Time{}
	err := r.run(ctx, ident, func(db DBTX) error {
		if _, err := db.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('analysis_requests:' || $1::text, 0))", ident.TenantID); err != nil {
			return err
		}
		if _, err := db.Exec(ctx, "DELETE FROM analysis_requests WHERE customer_id = $1 AND requested_at <= $2",
			ident.TenantID, now.Add(-window)); err != nil {
			return err
		}
		var (
			count  int
			oldest *time.Time
		)
		if err := db.QueryRow(ctx, "SELECT count(*), min(requested_at) FROM analysis_requests WHERE customer_id = $1",
			ident.TenantID).Scan(&count, &oldest); err != nil {
			return err
		}
		if count >= limit {
			until = oldest.Add(window)
			return nil
		}
		allowed = true
		_, err := db.Exec(ctx, "INSERT INTO analysis_requests (customer_id, job_id, requested_at) VALUES ($1, $2, $3)",
			ident.TenantID, jobID, now)
		return err
	})
	return allowed, until, err
}
