package repositories

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"cv/internal/identity"
	"cv/internal/models"
)

// Interviews keeps the interview prep of each of a person's jobs, one per language.
type Interviews interface {
	// Interview is the prep for the job in language; nil when there is none.
	Interview(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, language string) (*models.InterviewPrep, error)
	// InterviewByID is the prep id; nil when the person has no such prep.
	InterviewByID(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (*models.InterviewPrep, error)
	// StartInterview marks the prep for the job and language writing, replacing what it held and its edits.
	StartInterview(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, language string) (*models.InterviewPrep, error)
	// FinishInterview keeps how writing the prep id ended.
	FinishInterview(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, prep models.InterviewPrep) error
	// EditInterview keeps the person's edit of a ready prep; nil when there is no ready prep id.
	EditInterview(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, edited models.InterviewContent) (*models.InterviewPrep, error)
	DeleteInterview(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (bool, error)
}

const interviewColumns = "id, job_id, language, status, written, edited, model, refused, reason, limit_until, edited_at, updated_at"

func scanInterview(row pgx.CollectableRow) (models.InterviewPrep, error) {
	var (
		prep    models.InterviewPrep
		id      uuid.UUID
		updated time.Time
	)
	if err := row.Scan(&id, &prep.JobID, &prep.Language, &prep.Status, &prep.Written, &prep.Edited, &prep.Model, &prep.Refused,
		&prep.Reason, &prep.LimitUntil, &prep.EditedAt, &updated); err != nil {
		return prep, err
	}
	prep.ID, prep.UpdatedAt = &id, &updated
	return prep, nil
}

// oneInterview runs query through the caller's scope and returns its one row; nil for none.
func (r *PgCvRepository) oneInterview(ctx context.Context, ident identity.IdentityContext, query string, args ...any) (*models.InterviewPrep, error) {
	var found *models.InterviewPrep
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		prep, err := pgx.CollectExactlyOneRow(rows, scanInterview)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		found = &prep
		return err
	})
	return found, err
}

func (r *PgCvRepository) Interview(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, language string) (*models.InterviewPrep, error) {
	return r.oneInterview(ctx, ident, "SELECT "+interviewColumns+" FROM interview_preps WHERE "+owner+" AND job_id = $2 AND language = $3",
		ident.TenantID, jobID, language)
}

func (r *PgCvRepository) InterviewByID(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (*models.InterviewPrep, error) {
	return r.oneInterview(ctx, ident, "SELECT "+interviewColumns+" FROM interview_preps WHERE "+owner+" AND id = $2", ident.TenantID, id)
}

func (r *PgCvRepository) StartInterview(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, language string) (*models.InterviewPrep, error) {
	return r.oneInterview(ctx, ident, `INSERT INTO interview_preps (customer_id, subject, job_id, language, status) VALUES ($1, $2, $3, $4, 'writing')
ON CONFLICT (customer_id, job_id, language) DO UPDATE SET subject = EXCLUDED.subject, status = 'writing', written = NULL, edited = NULL,
model = '', refused = 0, reason = '', limit_until = NULL, edited_at = NULL, updated_at = NOW() RETURNING `+interviewColumns,
		ident.TenantID, ident.Subject, jobID, language)
}

func (r *PgCvRepository) FinishInterview(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, prep models.InterviewPrep) error {
	return r.run(ctx, ident, func(db DBTX) error {
		_, err := db.Exec(ctx, `UPDATE interview_preps SET status = $3, written = $4, model = $5, refused = $6, reason = $7, limit_until = $8,
updated_at = NOW() WHERE `+owner+` AND id = $2 AND status = 'writing'`,
			ident.TenantID, id, prep.Status, prep.Written, prep.Model, prep.Refused, prep.Reason, prep.LimitUntil)
		return err
	})
}

func (r *PgCvRepository) EditInterview(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, edited models.InterviewContent) (*models.InterviewPrep, error) {
	return r.oneInterview(ctx, ident, `UPDATE interview_preps SET edited = $3, edited_at = NOW(), updated_at = NOW()
WHERE `+owner+` AND id = $2 AND status = 'ready' RETURNING `+interviewColumns, ident.TenantID, id, edited)
}

func (r *PgCvRepository) DeleteInterview(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (bool, error) {
	removed := false
	err := r.run(ctx, ident, func(db DBTX) error {
		tag, err := db.Exec(ctx, "DELETE FROM interview_preps WHERE "+owner+" AND id = $2", ident.TenantID, id)
		removed = err == nil && tag.RowsAffected() > 0
		return err
	})
	return removed, err
}
