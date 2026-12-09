// Package repositories holds the persistence contracts and their pgx
// implementations.
//
// Every row belongs to the identity's tenant (a person), and every query is
// scoped to it; subject records who wrote the row. Services depend on the interface, so unit tests
// substitute an in-memory implementation.
package repositories

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"applications/internal/apperrors"
	"applications/internal/identity"
	"applications/internal/models"
)

// ApplicationRepository is the persistence contract for applications, their
// interviews and skips. Put applies the status rules of
// docs/api/applications.md. A nil result (or false) without an error means the
// application or interview does not exist.
type ApplicationRepository interface {
	List(ctx context.Context, ident identity.IdentityContext) ([]models.Application, error)
	Put(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, change models.StatusChange) (*models.Application, error)
	SetNote(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, note *string) (*models.Application, error)
	Delete(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID) (bool, error)
	AddInterview(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, fields models.InterviewFields) (*models.Interview, error)
	UpdateInterview(ctx context.Context, ident identity.IdentityContext, jobID, id uuid.UUID, fields models.InterviewFields) (*models.Interview, error)
	DeleteInterview(ctx context.Context, ident identity.IdentityContext, jobID, id uuid.UUID) (bool, error)
	Skips(ctx context.Context, ident identity.IdentityContext) ([]uuid.UUID, error)
	Skip(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, score models.Score) error
	Unskip(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID) error
	ClearSkips(ctx context.Context, ident identity.IdentityContext) error
	FitOverrides(ctx context.Context, ident identity.IdentityContext) ([]models.FitOverride, error)
	PutFitOverride(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, fit float64, scoreVersion int) (*models.FitOverride, error)
	DeleteFitOverride(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID) error
}

// MaxInterviews is how many interviews an application may have.
const MaxInterviews = 20

// TooManyEntries refuses an entry beyond limit: 409, with the limit.
func TooManyEntries(limit int) *apperrors.Error {
	err := apperrors.New(apperrors.ConstraintViolation, fmt.Sprintf("An application holds at most %d interviews", limit))
	err.Context = map[string]any{"reason": "too_many_entries", "limit": limit}
	return err
}

const (
	applicationColumns = "job_id, status, saved_at, cv_ready_at, applied_at, contacted_at, interview_at, offer_at, closed_at, " +
		"outcome, contact_channel, contact_note, note, created_at, updated_at, score, score_version, fit"
	interviewColumns   = "id, job_id, round, format, starts_at, minutes, place, with_whom, notes, created_at, updated_at"
	fitOverrideColumns = "job_id, fit, score_version, kept_at"
	// owner matches the $1 tenant.
	owner = "customer_id = $1"
)

// putApplication creates the application with the status's timestamp, or
// moves an existing one: cv_ready keeps an application that got further in
// its status, a status the application is not already in gets a new
// timestamp ($10, or now), and every other timestamp is kept. The outcome
// comes only with closed and goes when the application leaves it; contacted
// replaces the channel and its note, which later statuses keep. A score and
// its fit are taken only with saved, and kept through the later statuses.
const putApplication = `INSERT INTO applications (customer_id, subject, job_id, status, saved_at, cv_ready_at, applied_at, contacted_at,
                          interview_at, offer_at, closed_at, score, score_version, outcome, contact_channel, contact_note, fit)
VALUES ($1, $2, $3, $4::text,
        CASE WHEN $4::text = 'saved' THEN COALESCE($10::timestamptz, NOW()) END,
        CASE WHEN $4::text = 'cv_ready' THEN COALESCE($10::timestamptz, NOW()) END,
        CASE WHEN $4::text = 'applied' THEN COALESCE($10::timestamptz, NOW()) END,
        CASE WHEN $4::text = 'contacted' THEN COALESCE($10::timestamptz, NOW()) END,
        CASE WHEN $4::text = 'interview' THEN COALESCE($10::timestamptz, NOW()) END,
        CASE WHEN $4::text = 'offer' THEN COALESCE($10::timestamptz, NOW()) END,
        CASE WHEN $4::text = 'closed' THEN COALESCE($10::timestamptz, NOW()) END,
        CASE WHEN $4::text = 'saved' THEN $5::smallint END,
        CASE WHEN $4::text = 'saved' THEN $6::smallint END,
        CASE WHEN $4::text = 'closed' THEN $7::text END,
        CASE WHEN $4::text = 'contacted' THEN $8::text END,
        CASE WHEN $4::text = 'contacted' THEN $9::text END,
        CASE WHEN $4::text = 'saved' THEN $11::numeric END)
ON CONFLICT (customer_id, job_id) DO UPDATE SET
    status = CASE WHEN EXCLUDED.status = 'cv_ready' AND applications.status IN ('applied', 'contacted', 'interview', 'offer', 'closed')
                  THEN applications.status ELSE EXCLUDED.status END,
    saved_at = CASE WHEN EXCLUDED.status = 'saved' AND applications.status <> 'saved' THEN EXCLUDED.saved_at
                    ELSE applications.saved_at END,
    cv_ready_at = CASE WHEN EXCLUDED.status = 'cv_ready' AND applications.status <> 'cv_ready' THEN EXCLUDED.cv_ready_at
                       ELSE applications.cv_ready_at END,
    applied_at = CASE WHEN EXCLUDED.status = 'applied' AND applications.status <> 'applied' THEN EXCLUDED.applied_at
                      ELSE applications.applied_at END,
    contacted_at = CASE WHEN EXCLUDED.status = 'contacted' AND applications.status <> 'contacted' THEN EXCLUDED.contacted_at
                        ELSE applications.contacted_at END,
    interview_at = CASE WHEN EXCLUDED.status = 'interview' AND applications.status <> 'interview' THEN EXCLUDED.interview_at
                        ELSE applications.interview_at END,
    offer_at = CASE WHEN EXCLUDED.status = 'offer' AND applications.status <> 'offer' THEN EXCLUDED.offer_at
                    ELSE applications.offer_at END,
    closed_at = CASE WHEN EXCLUDED.status = 'closed' AND applications.status <> 'closed' THEN EXCLUDED.closed_at
                     ELSE applications.closed_at END,
    outcome = CASE WHEN EXCLUDED.status = 'closed' THEN EXCLUDED.outcome
                   WHEN EXCLUDED.status = 'cv_ready' AND applications.status = 'closed' THEN applications.outcome END,
    contact_channel = CASE WHEN EXCLUDED.status = 'contacted' THEN EXCLUDED.contact_channel ELSE applications.contact_channel END,
    contact_note = CASE WHEN EXCLUDED.status = 'contacted' THEN EXCLUDED.contact_note ELSE applications.contact_note END,
    score = CASE WHEN EXCLUDED.score IS NOT NULL THEN EXCLUDED.score ELSE applications.score END,
    score_version = CASE WHEN EXCLUDED.score IS NOT NULL THEN EXCLUDED.score_version ELSE applications.score_version END,
    fit = CASE WHEN EXCLUDED.score IS NOT NULL THEN EXCLUDED.fit ELSE applications.fit END,
    updated_at = NOW()
RETURNING ` + applicationColumns

// interviewStarted moves an application that has not reached interview yet to it.
const interviewStarted = `UPDATE applications SET
    status = CASE WHEN status IN ('saved', 'cv_ready', 'applied', 'contacted') THEN 'interview' ELSE status END,
    interview_at = CASE WHEN status IN ('saved', 'cv_ready', 'applied', 'contacted') THEN NOW() ELSE interview_at END,
    updated_at = NOW()
WHERE ` + owner + ` AND job_id = $2`

// DBTX is the query surface shared by *pgxpool.Pool and pgx.Tx.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	// Begin opens a transaction on a pool, a savepoint inside a transaction.
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Scope runs fn with the connection a caller's queries use.
// NewPgApplicationRepository runs fn on the pool; a scope may instead open a
// transaction bound to the caller.
type Scope func(ctx context.Context, ident identity.IdentityContext, fn func(DBTX) error) error

// PgApplicationRepository is the PostgreSQL implementation.
type PgApplicationRepository struct {
	scope Scope
}

func NewPgApplicationRepository(pool *pgxpool.Pool) *PgApplicationRepository {
	return &PgApplicationRepository{scope: func(_ context.Context, _ identity.IdentityContext, fn func(DBTX) error) error {
		return fn(pool)
	}}
}

// WithScope returns a copy whose queries run through scope.
func (r *PgApplicationRepository) WithScope(scope Scope) *PgApplicationRepository {
	scoped := *r
	scoped.scope = scope
	return &scoped
}

func (r *PgApplicationRepository) List(ctx context.Context, ident identity.IdentityContext) ([]models.Application, error) {
	var items []models.Application
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT "+applicationColumns+" FROM applications WHERE "+owner+
			" ORDER BY updated_at DESC, job_id", ident.TenantID)
		if err != nil {
			return err
		}
		if items, err = pgx.CollectRows(rows, scanApplication); err != nil {
			return err
		}
		return attachInterviews(ctx, db, ident, items)
	})
	if err != nil {
		return nil, err
	}
	return nonNil(items), nil
}

func (r *PgApplicationRepository) Put(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, change models.StatusChange) (*models.Application, error) {
	return r.one(ctx, ident, putApplication, ident.TenantID, ident.Subject, jobID, change.Status, change.Score.Score,
		change.Score.ScoreVersion, change.Outcome, change.Channel, change.ContactNote, change.At, change.Score.Fit)
}

func (r *PgApplicationRepository) SetNote(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, note *string) (*models.Application, error) {
	return r.one(ctx, ident, "UPDATE applications SET note = $3, updated_at = NOW() WHERE "+owner+" AND job_id = $2 RETURNING "+
		applicationColumns, ident.TenantID, jobID, note)
}

// one runs a statement that returns an application, and loads its interviews.
func (r *PgApplicationRepository) one(ctx context.Context, ident identity.IdentityContext, query string, args ...any) (*models.Application, error) {
	var application *models.Application
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		found, err := pgx.CollectExactlyOneRow(rows, scanApplication)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		items := []models.Application{found}
		if err := attachInterviews(ctx, db, ident, items); err != nil {
			return err
		}
		application = &items[0]
		return nil
	})
	if err != nil {
		return nil, err
	}
	return application, nil
}

// attachInterviews sets the interviews of each application, sorted by when they start.
func attachInterviews(ctx context.Context, db DBTX, ident identity.IdentityContext, items []models.Application) error {
	if len(items) == 0 {
		return nil
	}
	query, args := "SELECT "+interviewColumns+" FROM interviews WHERE "+owner, []any{ident.TenantID}
	if len(items) == 1 {
		query, args = query+" AND job_id = $2", append(args, items[0].JobID)
	}
	rows, err := db.Query(ctx, query+" ORDER BY starts_at, id", args...)
	if err != nil {
		return err
	}
	interviews, err := pgx.CollectRows(rows, scanInterview)
	if err != nil {
		return err
	}
	byJob := map[uuid.UUID][]models.Interview{}
	for _, interview := range interviews {
		byJob[interview.JobID] = append(byJob[interview.JobID], interview)
	}
	for i := range items {
		items[i].Interviews = nonNil(byJob[items[i].JobID])
	}
	return nil
}

// AddInterview adds an interview to the application and moves it to interview. The application stays locked from
// the count to the insert, so requests at once cannot pass MaxInterviews together.
func (r *PgApplicationRepository) AddInterview(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, fields models.InterviewFields) (*models.Interview, error) {
	var created *models.Interview
	err := r.runTx(ctx, ident, func(db DBTX) error {
		tag, err := db.Exec(ctx, "SELECT 1 FROM applications WHERE "+owner+" AND job_id = $2 FOR UPDATE", ident.TenantID, jobID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		var count int
		if err := db.QueryRow(ctx, "SELECT COUNT(*) FROM interviews WHERE "+owner+" AND job_id = $2", ident.TenantID, jobID).Scan(&count); err != nil {
			return err
		}
		if count >= MaxInterviews {
			return TooManyEntries(MaxInterviews)
		}
		rows, err := db.Query(ctx, "INSERT INTO interviews (customer_id, subject, job_id, round, format, starts_at, minutes, place, with_whom, notes) "+
			"VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING "+interviewColumns,
			ident.TenantID, ident.Subject, jobID, fields.Round, fields.Format, fields.StartsAt, fields.Minutes, fields.Place, fields.WithWhom, fields.Notes)
		if err != nil {
			return err
		}
		interview, err := pgx.CollectExactlyOneRow(rows, scanInterview)
		if err != nil {
			return err
		}
		created = &interview
		_, err = db.Exec(ctx, interviewStarted, ident.TenantID, jobID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (r *PgApplicationRepository) UpdateInterview(ctx context.Context, ident identity.IdentityContext, jobID, id uuid.UUID, fields models.InterviewFields) (*models.Interview, error) {
	var updated *models.Interview
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, "UPDATE interviews SET round = $4, format = $5, starts_at = $6, minutes = $7, place = $8, "+
			"with_whom = $9, notes = $10, updated_at = NOW() WHERE "+owner+" AND job_id = $2 AND id = $3 RETURNING "+interviewColumns,
			ident.TenantID, jobID, id, fields.Round, fields.Format, fields.StartsAt, fields.Minutes, fields.Place, fields.WithWhom, fields.Notes)
		if err != nil {
			return err
		}
		found, err := pgx.CollectExactlyOneRow(rows, scanInterview)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		updated = &found
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (r *PgApplicationRepository) DeleteInterview(ctx context.Context, ident identity.IdentityContext, jobID, id uuid.UUID) (bool, error) {
	return r.exec(ctx, ident, "DELETE FROM interviews WHERE "+owner+" AND job_id = $2 AND id = $3", jobID, id)
}

func (r *PgApplicationRepository) Delete(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID) (bool, error) {
	return r.exec(ctx, ident, "DELETE FROM applications WHERE "+owner+" AND job_id = $2", jobID)
}

func (r *PgApplicationRepository) Skips(ctx context.Context, ident identity.IdentityContext) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT job_id FROM skips WHERE "+owner+" ORDER BY skipped_at DESC, job_id", ident.TenantID)
		if err != nil {
			return err
		}
		ids, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		return err
	})
	if err != nil {
		return nil, err
	}
	return nonNil(ids), nil
}

// Skip records the skip with the score and fit shown; skipping again moves it to the top and keeps the earlier score
// and fit when no score is sent.
func (r *PgApplicationRepository) Skip(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, score models.Score) error {
	_, err := r.exec(ctx, ident, "INSERT INTO skips (customer_id, job_id, subject, score, score_version, fit) VALUES ($1, $2, $3, $4, $5, $6) "+
		"ON CONFLICT (customer_id, job_id) DO UPDATE SET skipped_at = NOW(), "+
		"score = CASE WHEN EXCLUDED.score IS NOT NULL THEN EXCLUDED.score ELSE skips.score END, "+
		"score_version = CASE WHEN EXCLUDED.score IS NOT NULL THEN EXCLUDED.score_version ELSE skips.score_version END, "+
		"fit = CASE WHEN EXCLUDED.score IS NOT NULL THEN EXCLUDED.fit ELSE skips.fit END",
		jobID, ident.Subject, score.Score, score.ScoreVersion, score.Fit)
	return err
}

func (r *PgApplicationRepository) Unskip(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID) error {
	_, err := r.exec(ctx, ident, "DELETE FROM skips WHERE "+owner+" AND job_id = $2", jobID)
	return err
}

func (r *PgApplicationRepository) ClearSkips(ctx context.Context, ident identity.IdentityContext) error {
	_, err := r.exec(ctx, ident, "DELETE FROM skips WHERE "+owner)
	return err
}

func (r *PgApplicationRepository) FitOverrides(ctx context.Context, ident identity.IdentityContext) ([]models.FitOverride, error) {
	var items []models.FitOverride
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT "+fitOverrideColumns+" FROM fit_overrides WHERE "+owner+" ORDER BY kept_at DESC, job_id", ident.TenantID)
		if err != nil {
			return err
		}
		items, err = pgx.CollectRows(rows, scanFitOverride)
		return err
	})
	if err != nil {
		return nil, err
	}
	return nonNil(items), nil
}

// PutFitOverride keeps the job anyway; keeping it again replaces the fit and score version and moves it to the top.
func (r *PgApplicationRepository) PutFitOverride(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, fit float64, scoreVersion int) (*models.FitOverride, error) {
	var kept models.FitOverride
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, "INSERT INTO fit_overrides (customer_id, job_id, subject, fit, score_version) VALUES ($1, $2, $3, $4, $5) "+
			"ON CONFLICT (customer_id, job_id) DO UPDATE SET fit = EXCLUDED.fit, score_version = EXCLUDED.score_version, kept_at = NOW() "+
			"RETURNING "+fitOverrideColumns, ident.TenantID, jobID, ident.Subject, fit, scoreVersion)
		if err != nil {
			return err
		}
		kept, err = pgx.CollectExactlyOneRow(rows, scanFitOverride)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &kept, nil
}

func (r *PgApplicationRepository) DeleteFitOverride(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID) error {
	_, err := r.exec(ctx, ident, "DELETE FROM fit_overrides WHERE "+owner+" AND job_id = $2", jobID)
	return err
}

// exec runs a statement whose first parameter is the caller's tenant, and
// reports whether it touched a row.
func (r *PgApplicationRepository) exec(ctx context.Context, ident identity.IdentityContext, query string, args ...any) (bool, error) {
	touched := false
	err := r.run(ctx, ident, func(db DBTX) error {
		tag, err := db.Exec(ctx, query, append([]any{ident.TenantID}, args...)...)
		touched = err == nil && tag.RowsAffected() > 0
		return err
	})
	return touched, err
}

// run executes fn through the scope and maps database errors to the RFC-007
// contract; an *apperrors.Error fn returns passes through.
func (r *PgApplicationRepository) run(ctx context.Context, ident identity.IdentityContext, fn func(DBTX) error) error {
	err := r.scope(ctx, ident, fn)
	var refused *apperrors.Error
	if errors.As(err, &refused) {
		return refused
	}
	if err != nil {
		return apperrors.FromDatabase(err)
	}
	return nil
}

// runTx is run with fn in a transaction of its own: a new one on a pool, a savepoint inside the scope's.
func (r *PgApplicationRepository) runTx(ctx context.Context, ident identity.IdentityContext, fn func(DBTX) error) error {
	return r.run(ctx, ident, func(db DBTX) error {
		return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return fn(tx) })
	})
}

func scanApplication(row pgx.CollectableRow) (models.Application, error) {
	var a models.Application
	err := row.Scan(&a.JobID, &a.Status, &a.SavedAt, &a.CVReadyAt, &a.AppliedAt, &a.ContactedAt, &a.InterviewAt, &a.OfferAt,
		&a.ClosedAt, &a.Outcome, &a.ContactChannel, &a.ContactNote, &a.Note, &a.CreatedAt, &a.UpdatedAt, &a.Score.Score, &a.ScoreVersion, &a.Fit)
	a.Interviews = []models.Interview{}
	return a, err
}

func scanInterview(row pgx.CollectableRow) (models.Interview, error) {
	var i models.Interview
	err := row.Scan(&i.ID, &i.JobID, &i.Round, &i.Format, &i.StartsAt, &i.Minutes, &i.Place, &i.WithWhom, &i.Notes, &i.CreatedAt, &i.UpdatedAt)
	return i, err
}

func scanFitOverride(row pgx.CollectableRow) (models.FitOverride, error) {
	var o models.FitOverride
	err := row.Scan(&o.JobID, &o.Fit, &o.ScoreVersion, &o.KeptAt)
	return o, err
}

// nonNil keeps empty lists serialised as [] rather than null.
func nonNil[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}
