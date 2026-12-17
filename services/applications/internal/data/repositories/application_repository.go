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
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"applications/internal/apperrors"
	"applications/internal/identity"
	"applications/internal/models"
)

// ApplicationRepository is the persistence contract for applications, their
// interviews, follow-ups and skips. Put applies the status rules of
// docs/api/applications.md. A nil result (or false) without an error means the
// application, interview or follow-up does not exist.
type ApplicationRepository interface {
	List(ctx context.Context, ident identity.IdentityContext) ([]models.Application, error)
	Put(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, change models.StatusChange) (*models.Application, error)
	SetNote(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, note *string) (*models.Application, error)
	Delete(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID) (bool, error)
	AddInterview(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, fields models.InterviewFields) (*models.Interview, error)
	UpdateInterview(ctx context.Context, ident identity.IdentityContext, jobID, id uuid.UUID, fields models.InterviewFields) (*models.Interview, error)
	DeleteInterview(ctx context.Context, ident identity.IdentityContext, jobID, id uuid.UUID) (bool, error)
	AddFollowUp(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, fields models.FollowUpFields) (*models.FollowUp, error)
	DeleteFollowUp(ctx context.Context, ident identity.IdentityContext, jobID, id uuid.UUID) (bool, error)
	SetRemindOn(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, day *time.Time) (*models.Application, error)
	Skips(ctx context.Context, ident identity.IdentityContext) ([]uuid.UUID, error)
	Skip(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, score models.Score) error
	Unskip(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID) error
	ClearSkips(ctx context.Context, ident identity.IdentityContext) error
	FitOverrides(ctx context.Context, ident identity.IdentityContext) ([]models.FitOverride, error)
	PutFitOverride(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, fit float64, scoreVersion int) (*models.FitOverride, error)
	DeleteFitOverride(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID) error
}

// How many interviews and follow-ups an application may have.
const (
	MaxInterviews = 20
	MaxFollowUps  = 10
)

// TooManyEntries refuses an entry beyond limit: 409, with the limit.
func TooManyEntries(entries string, limit int) *apperrors.Error {
	err := apperrors.New(apperrors.ConstraintViolation, fmt.Sprintf("An application holds at most %d %s", limit, entries))
	err.Context = map[string]any{"reason": "too_many_entries", "limit": limit}
	return err
}

// unsent are the statuses that take no follow-up and no reminder.
var unsent = []string{"saved", "cv_ready", "closed"}

// Sent reports whether an application at status takes follow-ups and a reminder.
func Sent(status string) bool {
	return !slices.Contains(unsent, status)
}

// NotSent refuses a follow-up or a reminder on an application that was not sent, or is closed: 409.
func NotSent() *apperrors.Error {
	err := apperrors.New(apperrors.ConstraintViolation, "Follow-ups and reminders need an application that was sent and is not closed")
	err.Context = map[string]any{"reason": "not_sent"}
	return err
}

const (
	applicationColumns = "job_id, status, saved_at, cv_ready_at, applied_at, contacted_at, interview_at, offer_at, closed_at, " +
		"outcome, contact_channel, contact_note, note, remind_on, created_at, updated_at, score, score_version, fit"
	interviewColumns   = "id, job_id, round, format, starts_at, minutes, place, with_whom, notes, created_at, updated_at"
	followUpColumns    = "id, job_id, sent_at, channel, note, created_at"
	fitOverrideColumns = "job_id, fit, score_version, kept_at"
	// owner matches the $1 tenant.
	owner = "customer_id = $1"
)

// putApplication creates the application with the status's timestamp, or
// moves an existing one: cv_ready keeps an application that got further in
// its status, and a status the application is not already in gets its
// timestamp: $10 when sent, else the one it took when it first reached that
// status (a reopen or an undo keeps it), else now. Closed is dated $10, or now,
// each time it is entered. Every other timestamp is kept. The outcome
// comes only with closed and goes when the application leaves it; contacted
// replaces the channel and its note, which later statuses keep. A score and
// its fit are taken only with saved, and kept through the later statuses.
// A status that takes no reminder (saved, cv_ready, closed; see unsent) clears
// it; cv_ready on a sent application keeps the sent status and the reminder.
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
    saved_at = CASE WHEN EXCLUDED.status = 'saved' AND applications.status <> 'saved' THEN COALESCE($10::timestamptz, applications.saved_at, NOW())
                    ELSE applications.saved_at END,
    cv_ready_at = CASE WHEN EXCLUDED.status = 'cv_ready' AND applications.status <> 'cv_ready' THEN COALESCE($10::timestamptz, applications.cv_ready_at, NOW())
                       ELSE applications.cv_ready_at END,
    applied_at = CASE WHEN EXCLUDED.status = 'applied' AND applications.status <> 'applied' THEN COALESCE($10::timestamptz, applications.applied_at, NOW())
                      ELSE applications.applied_at END,
    contacted_at = CASE WHEN EXCLUDED.status = 'contacted' AND applications.status <> 'contacted' THEN COALESCE($10::timestamptz, applications.contacted_at, NOW())
                        ELSE applications.contacted_at END,
    interview_at = CASE WHEN EXCLUDED.status = 'interview' AND applications.status <> 'interview' THEN COALESCE($10::timestamptz, applications.interview_at, NOW())
                        ELSE applications.interview_at END,
    offer_at = CASE WHEN EXCLUDED.status = 'offer' AND applications.status <> 'offer' THEN COALESCE($10::timestamptz, applications.offer_at, NOW())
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
    remind_on = CASE WHEN EXCLUDED.status IN ('saved', 'closed')
                       OR (EXCLUDED.status = 'cv_ready' AND applications.status NOT IN ('applied', 'contacted', 'interview', 'offer'))
                     THEN NULL ELSE applications.remind_on END,
    updated_at = NOW()
RETURNING ` + applicationColumns

// interviewStarted moves an application that has not reached interview yet to it.
const interviewStarted = `UPDATE applications SET
    status = CASE WHEN status IN ('saved', 'cv_ready', 'applied', 'contacted') THEN 'interview' ELSE status END,
    interview_at = CASE WHEN status IN ('saved', 'cv_ready', 'applied', 'contacted') THEN COALESCE(interview_at, NOW()) ELSE interview_at END,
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
		return attachEntries(ctx, db, ident, items)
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

// one runs a statement that returns an application, and loads its interviews and follow-ups.
func (r *PgApplicationRepository) one(ctx context.Context, ident identity.IdentityContext, query string, args ...any) (*models.Application, error) {
	var application *models.Application
	err := r.run(ctx, ident, func(db DBTX) error {
		var err error
		application, err = loadOne(ctx, db, ident, query, args...)
		return err
	})
	if err != nil {
		return nil, err
	}
	return application, nil
}

func loadOne(ctx context.Context, db DBTX, ident identity.IdentityContext, query string, args ...any) (*models.Application, error) {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectExactlyOneRow(rows, scanApplication)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	items := []models.Application{found}
	if err := attachEntries(ctx, db, ident, items); err != nil {
		return nil, err
	}
	return &items[0], nil
}

// attachEntries sets the interviews of each application, sorted by when they start, and its follow-ups, sorted by
// when they were sent.
func attachEntries(ctx context.Context, db DBTX, ident identity.IdentityContext, items []models.Application) error {
	if len(items) == 0 {
		return nil
	}
	interviews, err := entriesByJob(ctx, db, ident, items, "SELECT "+interviewColumns+" FROM interviews", "starts_at, id",
		scanInterview, func(i models.Interview) uuid.UUID { return i.JobID })
	if err != nil {
		return err
	}
	followUps, err := entriesByJob(ctx, db, ident, items, "SELECT "+followUpColumns+" FROM follow_ups", "sent_at, id",
		scanFollowUp, func(f models.FollowUp) uuid.UUID { return f.JobID })
	if err != nil {
		return err
	}
	for i := range items {
		items[i].Interviews = nonNil(interviews[items[i].JobID])
		items[i].FollowUps = nonNil(followUps[items[i].JobID])
	}
	return nil
}

// entriesByJob runs selectFrom for the caller's applications in items, in order, and groups the rows by job.
func entriesByJob[T any](ctx context.Context, db DBTX, ident identity.IdentityContext, items []models.Application, selectFrom, order string,
	scan pgx.RowToFunc[T], jobOf func(T) uuid.UUID) (map[uuid.UUID][]T, error) {
	query, args := selectFrom+" WHERE "+owner, []any{ident.TenantID}
	if len(items) == 1 {
		query, args = query+" AND job_id = $2", append(args, items[0].JobID)
	}
	rows, err := db.Query(ctx, query+" ORDER BY "+order, args...)
	if err != nil {
		return nil, err
	}
	entries, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, err
	}
	byJob := map[uuid.UUID][]T{}
	for _, entry := range entries {
		byJob[jobOf(entry)] = append(byJob[jobOf(entry)], entry)
	}
	return byJob, nil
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
			return TooManyEntries("interviews", MaxInterviews)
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

// lockStatus locks the caller's application for the rest of the transaction and returns its status; "" when there
// is none.
func lockStatus(ctx context.Context, db DBTX, ident identity.IdentityContext, jobID uuid.UUID) (string, error) {
	var status string
	err := db.QueryRow(ctx, "SELECT status FROM applications WHERE "+owner+" AND job_id = $2 FOR UPDATE", ident.TenantID, jobID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return status, err
}

// AddFollowUp records a follow-up sent on the application, which moves updated_at and clears the reminder; the
// status stays. The application stays locked from the count to the insert, so requests at once cannot pass
// MaxFollowUps together.
func (r *PgApplicationRepository) AddFollowUp(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, fields models.FollowUpFields) (*models.FollowUp, error) {
	var created *models.FollowUp
	err := r.runTx(ctx, ident, func(db DBTX) error {
		status, err := lockStatus(ctx, db, ident, jobID)
		if err != nil || status == "" {
			return err
		}
		if !Sent(status) {
			return NotSent()
		}
		var count int
		if err := db.QueryRow(ctx, "SELECT COUNT(*) FROM follow_ups WHERE "+owner+" AND job_id = $2", ident.TenantID, jobID).Scan(&count); err != nil {
			return err
		}
		if count >= MaxFollowUps {
			return TooManyEntries("follow-ups", MaxFollowUps)
		}
		rows, err := db.Query(ctx, "INSERT INTO follow_ups (customer_id, subject, job_id, sent_at, channel, note) "+
			"VALUES ($1, $2, $3, COALESCE($4::timestamptz, NOW()), $5, $6) RETURNING "+followUpColumns,
			ident.TenantID, ident.Subject, jobID, fields.SentAt, fields.Channel, fields.Note)
		if err != nil {
			return err
		}
		followUp, err := pgx.CollectExactlyOneRow(rows, scanFollowUp)
		if err != nil {
			return err
		}
		created = &followUp
		_, err = db.Exec(ctx, "UPDATE applications SET remind_on = NULL, updated_at = NOW() WHERE "+owner+" AND job_id = $2", ident.TenantID, jobID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (r *PgApplicationRepository) DeleteFollowUp(ctx context.Context, ident identity.IdentityContext, jobID, id uuid.UUID) (bool, error) {
	return r.exec(ctx, ident, "DELETE FROM follow_ups WHERE "+owner+" AND job_id = $2 AND id = $3", jobID, id)
}

// SetRemindOn sets the day to follow up on, or clears it when day is nil; a day needs an application that was sent
// and is not closed.
func (r *PgApplicationRepository) SetRemindOn(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, day *time.Time) (*models.Application, error) {
	var application *models.Application
	err := r.runTx(ctx, ident, func(db DBTX) error {
		status, err := lockStatus(ctx, db, ident, jobID)
		if err != nil || status == "" {
			return err
		}
		if day != nil && !Sent(status) {
			return NotSent()
		}
		application, err = loadOne(ctx, db, ident, "UPDATE applications SET remind_on = $3::date, updated_at = NOW() WHERE "+owner+
			" AND job_id = $2 RETURNING "+applicationColumns, ident.TenantID, jobID, day)
		return err
	})
	if err != nil {
		return nil, err
	}
	return application, nil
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
	var remindOn *time.Time
	err := row.Scan(&a.JobID, &a.Status, &a.SavedAt, &a.CVReadyAt, &a.AppliedAt, &a.ContactedAt, &a.InterviewAt, &a.OfferAt,
		&a.ClosedAt, &a.Outcome, &a.ContactChannel, &a.ContactNote, &a.Note, &remindOn, &a.CreatedAt, &a.UpdatedAt, &a.Score.Score,
		&a.ScoreVersion, &a.Fit)
	if remindOn != nil {
		day := remindOn.Format(time.DateOnly)
		a.RemindOn = &day
	}
	a.Interviews, a.FollowUps = []models.Interview{}, []models.FollowUp{}
	return a, err
}

func scanInterview(row pgx.CollectableRow) (models.Interview, error) {
	var i models.Interview
	err := row.Scan(&i.ID, &i.JobID, &i.Round, &i.Format, &i.StartsAt, &i.Minutes, &i.Place, &i.WithWhom, &i.Notes, &i.CreatedAt, &i.UpdatedAt)
	return i, err
}

func scanFollowUp(row pgx.CollectableRow) (models.FollowUp, error) {
	var f models.FollowUp
	err := row.Scan(&f.ID, &f.JobID, &f.SentAt, &f.Channel, &f.Note, &f.CreatedAt)
	return f, err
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
