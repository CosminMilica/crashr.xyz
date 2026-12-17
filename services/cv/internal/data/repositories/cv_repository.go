// Package repositories holds the persistence contracts and their pgx
// implementations.
//
// Every CV belongs to the identity's tenant (a person; subject records who
// asked for it), and every API query is scoped to the caller. The queue methods serve the worker, which writes CVs
// for every caller. Services depend on the interfaces, so unit tests substitute
// in-memory implementations.
package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"cv/internal/apperrors"
	"cv/internal/identity"
	"cv/internal/models"
)

// NewCv is a CV as it is queued.
type NewCv struct {
	JobID           uuid.UUID
	Request         models.CvRequest
	ProfileSnapshot json.RawMessage
	JobSnapshot     json.RawMessage
	JobTitle        string
	Company         string
	FileName        string
}

// CvRepository is the API's persistence contract.
type CvRepository interface {
	Create(ctx context.Context, ident identity.IdentityContext, cv NewCv) (*models.Cv, error)
	Get(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (*models.Cv, error)
	List(ctx context.Context, ident identity.IdentityContext, jobID *uuid.UUID) ([]models.Cv, error)
	// Summaries is List without the written CV: only the fields of models.CvSummary.
	Summaries(ctx context.Context, ident identity.IdentityContext, jobID *uuid.UUID) ([]models.CvSummary, error)
	Delete(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (bool, error)
	// Source is the request and snapshots a CV was written from; nil when the person has no such CV.
	Source(ctx context.Context, ident identity.IdentityContext, cvID uuid.UUID) (*Task, error)
	// SaveTailored keeps the person's edit of a ready CV with its new ATS check; nil when there is no ready CV id.
	SaveTailored(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, tailored models.CvDocument, ats models.Ats) (*models.Cv, error)
}

// Task is a queued CV as the worker takes it.
type Task struct {
	ID uuid.UUID
	// Tenant is the person the CV is written for.
	Tenant    uuid.UUID
	Request   models.CvRequest
	Profile   models.Profile
	Job       models.Job
	CreatedAt time.Time
	// Refused are the claims the person refused, never to be written for them.
	Refused []string
}

// Queue is the worker's persistence contract.
type Queue interface {
	// Claim moves the oldest queued CV to writing and returns it; nil when none is queued.
	Claim(ctx context.Context) (*Task, error)
	// Checking, Complete, Fail, Release and Touch answer ErrNotWriting when the CV is no longer being written.
	Checking(ctx context.Context, id uuid.UUID, preview *models.Preview) error
	Complete(ctx context.Context, id uuid.UUID, written models.Written, by models.Authorship) error
	Fail(ctx context.Context, id uuid.UUID) error
	// Release puts a CV the worker was writing back in the queue, or fails it once tried MaxAttempts times.
	Release(ctx context.Context, id uuid.UUID) error
	// Touch marks a CV being written as alive, so Recover leaves it.
	Touch(ctx context.Context, id uuid.UUID) error
	// Recover does what Release does for every CV left in writing or checking, untouched for longer than olderThan.
	Recover(ctx context.Context, olderThan time.Duration) error
}

// ErrNotWriting is why a queue change touched no CV: it is no longer being written (taken back, finished or deleted).
var ErrNotWriting = errors.New("repositories: the CV is no longer being written")

// Analyses keeps each job's analysis, so it is read once per job.
type Analyses interface {
	Analysis(ctx context.Context, jobID uuid.UUID) (json.RawMessage, error)
	SaveAnalysis(ctx context.Context, jobID uuid.UUID, analysis json.RawMessage, model string) error
}

// StoredProbe is a job's questions as kept.
type StoredProbe struct {
	Fingerprint string
	Status      string
	Questions   []models.ProbeQuestion
	UpdatedAt   time.Time
}

// Probes keeps the questions Prepare your CV asks for each of a person's jobs.
type Probes interface {
	Probe(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID) (*StoredProbe, error)
	SaveProbe(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, probe StoredProbe) error
}

// Letters keeps the cover letter and messages written for each CV.
type Letters interface {
	Letter(ctx context.Context, ident identity.IdentityContext, cvID uuid.UUID) (*models.Letter, error)
	SaveLetter(ctx context.Context, ident identity.IdentityContext, cvID uuid.UUID, letter models.Letter) error
	// Source is what the CV was written from: its request and its snapshots of the profile and the job.
	Source(ctx context.Context, ident identity.IdentityContext, cvID uuid.UUID) (*Task, error)
}

// MaxAttempts is how many times the worker takes a CV before it gives up.
const MaxAttempts = 3

// HeartbeatEvery is how often the worker touches the CV it is writing.
const HeartbeatEvery = time.Minute

// StaleAfter is how long a CV in writing or checking may go untouched before Recover takes it back: several missed
// heartbeats, so a CV a live worker is writing is never queued again.
const StaleAfter = 5 * time.Minute

const (
	cvColumns      = "id, job_id, status, created_at, updated_at, job_title, company, file_name, preview, written, written_by, model, refused, rules_reason, limit_until, edited_at"
	summaryColumns = "id, job_id, status, created_at, updated_at, job_title, company"
	// owner matches the $1 tenant.
	owner = "customer_id = $1"
)

// DBTX is the query surface shared by *pgxpool.Pool and pgx.Tx.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	// Begin opens a transaction on a pool, a savepoint inside a transaction.
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Scope runs fn with the connection a caller's queries use. NewPgCvRepository
// runs fn on the pool; a scope may instead open a transaction bound to the caller.
type Scope func(ctx context.Context, ident identity.IdentityContext, fn func(DBTX) error) error

// PgCvRepository is the PostgreSQL implementation of both contracts.
type PgCvRepository struct {
	pool  *pgxpool.Pool
	scope Scope
}

func NewPgCvRepository(pool *pgxpool.Pool) *PgCvRepository {
	return &PgCvRepository{pool: pool, scope: func(_ context.Context, _ identity.IdentityContext, fn func(DBTX) error) error {
		return fn(pool)
	}}
}

// WithScope returns a copy whose API queries run through scope.
func (r *PgCvRepository) WithScope(scope Scope) *PgCvRepository {
	scoped := *r
	scoped.scope = scope
	return &scoped
}

func (r *PgCvRepository) Create(ctx context.Context, ident identity.IdentityContext, cv NewCv) (*models.Cv, error) {
	request, err := json.Marshal(cv.Request)
	if err != nil {
		return nil, apperrors.NewInternal(err)
	}
	var created models.Cv
	err = r.scope(ctx, ident, func(db DBTX) error {
		return inTx(ctx, db, func(tx DBTX) error {
			// One person's requests queue one at a time, so two at once cannot both pass the checks below.
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('cvs:' || $1::text, 0))", ident.TenantID); err != nil {
				return err
			}
			rows, err := tx.Query(ctx, "SELECT "+cvColumns+" FROM cvs WHERE "+owner+" AND "+pending+
				" AND job_id = $2 AND COALESCE(request->>'language', 'en') = $3 ORDER BY created_at DESC LIMIT 1",
				ident.TenantID, cv.JobID, requestLanguage(cv.Request.Language))
			if err != nil {
				return err
			}
			waiting, err := pgx.CollectRows(rows, scanCv)
			if err != nil {
				return err
			}
			if len(waiting) > 0 {
				created = waiting[0]
				return nil
			}
			var count int
			if err := tx.QueryRow(ctx, "SELECT COUNT(*) FROM cvs WHERE "+owner+" AND "+pending, ident.TenantID).Scan(&count); err != nil {
				return err
			}
			if count >= MaxPending {
				return ErrQueueFull
			}
			rows, err = tx.Query(ctx, `INSERT INTO cvs (customer_id, subject, job_id, request, profile_snapshot, job_snapshot,
job_title, company, file_name) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING `+cvColumns,
				ident.TenantID, ident.Subject, cv.JobID, request, cv.ProfileSnapshot, cv.JobSnapshot, cv.JobTitle, cv.Company, cv.FileName)
			if err != nil {
				return err
			}
			created, err = pgx.CollectExactlyOneRow(rows, scanCv)
			return err
		})
	})
	if errors.Is(err, ErrQueueFull) {
		return nil, err
	}
	if err != nil {
		return nil, apperrors.FromDatabase(err)
	}
	return &created, nil
}

// MaxPending is how many CVs one person may have waiting: queued, being written or being checked.
const MaxPending = 2

// ErrQueueFull is why Create queued nothing: the person already has MaxPending CVs waiting.
var ErrQueueFull = errors.New("repositories: too many CVs waiting")

// pending matches a CV not written yet.
const pending = "status IN ('queued', 'writing', 'checking')"

// requestLanguage is a request's language as kept, English when it names none.
func requestLanguage(language string) string {
	if language == "" {
		return "en"
	}
	return language
}

// inTx runs fn in a transaction of db: a new one on a pool, a savepoint inside a transaction.
func inTx(ctx context.Context, db DBTX, fn func(DBTX) error) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return fn(tx) })
}

func (r *PgCvRepository) Get(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (*models.Cv, error) {
	var found *models.Cv
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT "+cvColumns+" FROM cvs WHERE "+owner+" AND id = $2", ident.TenantID, id)
		if err != nil {
			return err
		}
		cv, err := pgx.CollectExactlyOneRow(rows, scanCv)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		found = &cv
		return err
	})
	return found, err
}

func (r *PgCvRepository) List(ctx context.Context, ident identity.IdentityContext, jobID *uuid.UUID) ([]models.Cv, error) {
	var items []models.Cv
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT "+cvColumns+" FROM cvs WHERE "+owner+
			" AND ($2::uuid IS NULL OR job_id = $2) ORDER BY created_at DESC, id", ident.TenantID, jobID)
		if err != nil {
			return err
		}
		items, err = pgx.CollectRows(rows, scanCv)
		return err
	})
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []models.Cv{}
	}
	return items, nil
}

func (r *PgCvRepository) Summaries(ctx context.Context, ident identity.IdentityContext, jobID *uuid.UUID) ([]models.CvSummary, error) {
	var items []models.CvSummary
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT "+summaryColumns+" FROM cvs WHERE "+owner+
			" AND ($2::uuid IS NULL OR job_id = $2) ORDER BY created_at DESC, id", ident.TenantID, jobID)
		if err != nil {
			return err
		}
		items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.CvSummary, error) {
			var cv models.CvSummary
			err := row.Scan(&cv.ID, &cv.JobID, &cv.Status, &cv.CreatedAt, &cv.UpdatedAt, &cv.JobTitle, &cv.Company)
			return cv, err
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []models.CvSummary{}
	}
	return items, nil
}

func (r *PgCvRepository) SaveTailored(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, tailored models.CvDocument, ats models.Ats) (*models.Cv, error) {
	document, err := json.Marshal(tailored)
	if err != nil {
		return nil, err
	}
	check, err := json.Marshal(ats)
	if err != nil {
		return nil, err
	}
	var saved *models.Cv
	err = r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, `UPDATE cvs SET written = jsonb_set(jsonb_set(written, '{tailored}', $3::jsonb), '{ats}', $4::jsonb),
edited_at = NOW(), updated_at = NOW() WHERE `+owner+` AND id = $2 AND status = 'ready' AND written IS NOT NULL RETURNING `+cvColumns,
			ident.TenantID, id, document, check)
		if err != nil {
			return err
		}
		cv, err := pgx.CollectExactlyOneRow(rows, scanCv)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		saved = &cv
		return err
	})
	return saved, err
}

func (r *PgCvRepository) Delete(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (bool, error) {
	removed := false
	err := r.run(ctx, ident, func(db DBTX) error {
		tag, err := db.Exec(ctx, "DELETE FROM cvs WHERE "+owner+" AND id = $2", ident.TenantID, id)
		removed = err == nil && tag.RowsAffected() > 0
		return err
	})
	return removed, err
}

// Claim takes the oldest queued CV for the worker. Its snapshots are read after the claim is committed, so a CV
// whose snapshots cannot be read is marked failed instead of being claimed again on every poll.
func (r *PgCvRepository) Claim(ctx context.Context) (*Task, error) {
	var (
		task                     Task
		request, profile, jobRaw []byte
	)
	err := r.pool.QueryRow(ctx, "SELECT id, customer_id, request, profile_snapshot, job_snapshot, created_at FROM cv_claim()").
		Scan(&task.ID, &task.Tenant, &request, &profile, &jobRaw, &task.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, apperrors.FromDatabase(err)
	}
	if err := task.decode(request, profile, jobRaw); err != nil {
		if failErr := r.Fail(ctx, task.ID); failErr != nil {
			return nil, errors.Join(err, failErr)
		}
		return nil, fmt.Errorf("cv %s has unreadable snapshots and is failed: %w", task.ID, err)
	}
	err = pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.current_tenant', $1, true)", task.Tenant.String()); err != nil {
			return err
		}
		task.Refused, err = refusedTexts(ctx, tx, task.Tenant)
		return err
	})
	if err != nil {
		return nil, errors.Join(apperrors.FromDatabase(err), r.Release(ctx, task.ID))
	}
	return &task, nil
}

// decode reads a CV's request and its profile and job snapshots.
func (t *Task) decode(request, profile, job []byte) error {
	for _, part := range []struct {
		raw    []byte
		target any
	}{{request, &t.Request}, {profile, &t.Profile}, {job, &t.Job}} {
		if err := json.Unmarshal(part.raw, part.target); err != nil {
			return err
		}
	}
	return nil
}

func (r *PgCvRepository) Checking(ctx context.Context, id uuid.UUID, preview *models.Preview) error {
	return r.update(ctx, id, "UPDATE cvs SET status = 'checking', preview = $2, updated_at = NOW() WHERE id = $1 AND status IN ('writing', 'checking')", id, preview)
}

func (r *PgCvRepository) Touch(ctx context.Context, id uuid.UUID) error {
	return r.update(ctx, id, "UPDATE cvs SET updated_at = NOW() WHERE id = $1 AND status IN ('writing', 'checking')", id)
}

func (r *PgCvRepository) Complete(ctx context.Context, id uuid.UUID, written models.Written, by models.Authorship) error {
	return r.update(ctx, id, `UPDATE cvs SET status = 'ready', written = $2, written_by = $3, model = $4, refused = $5, rules_reason = $6,
limit_until = $7, trace = $8, updated_at = NOW() WHERE id = $1 AND status IN ('writing', 'checking')`, id, written, by.WrittenBy, by.Model, by.Refused, by.RulesReason, by.LimitUntil, trace(by.Trace))
}

// trace is a CV's trace as the column takes it: NULL when there is none.
func trace(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return raw
}

func (r *PgCvRepository) Fail(ctx context.Context, id uuid.UUID) error {
	return r.update(ctx, id, "UPDATE cvs SET status = 'failed', updated_at = NOW() WHERE id = $1", id)
}

func (r *PgCvRepository) Release(ctx context.Context, id uuid.UUID) error {
	return r.update(ctx, id, `UPDATE cvs SET status = CASE WHEN attempts >= $2 THEN 'failed' ELSE 'queued' END, updated_at = NOW()
WHERE id = $1 AND status IN ('writing', 'checking')`, id, MaxAttempts)
}

func (r *PgCvRepository) Recover(ctx context.Context, olderThan time.Duration) error {
	if _, err := r.pool.Exec(ctx, "SELECT cv_recover($1, make_interval(secs => $2))", MaxAttempts, olderThan.Seconds()); err != nil {
		return apperrors.FromDatabase(err)
	}
	return nil
}

// update changes the CV id inside a transaction bound to its tenant, so row-level security admits the change; it
// answers ErrNotWriting when query changed no row.
func (r *PgCvRepository) update(ctx context.Context, id uuid.UUID, query string, args ...any) error {
	var changed int64
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.current_tenant', COALESCE(cv_tenant($1)::text, ''), true)", id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, query, args...)
		changed = tag.RowsAffected()
		return err
	})
	if err != nil {
		return apperrors.FromDatabase(err)
	}
	if changed == 0 {
		return ErrNotWriting
	}
	return nil
}

// run executes fn through the scope and maps database errors to the RFC-007 contract.
func (r *PgCvRepository) run(ctx context.Context, ident identity.IdentityContext, fn func(DBTX) error) error {
	if err := r.scope(ctx, ident, fn); err != nil {
		return apperrors.FromDatabase(err)
	}
	return nil
}

func scanCv(row pgx.CollectableRow) (models.Cv, error) {
	var (
		cv      models.Cv
		written *models.Written
	)
	if err := row.Scan(&cv.ID, &cv.JobID, &cv.Status, &cv.CreatedAt, &cv.UpdatedAt, &cv.JobTitle, &cv.Company,
		&cv.FileName, &cv.Preview, &written, &cv.WrittenBy, &cv.Model, &cv.Refused, &cv.RulesReason, &cv.LimitUntil, &cv.EditedAt); err != nil {
		return cv, err
	}
	if written != nil {
		cv.Highlights = written.Highlights
		cv.Profile = &written.Profile
		cv.Tailored = &written.Tailored
		cv.Ats = &written.Ats
		cv.Tailoring = written.Tailoring
	}
	return cv, nil
}

// Analysis is the job's stored analysis; nil when there is none.
func (r *PgCvRepository) Analysis(ctx context.Context, jobID uuid.UUID) (json.RawMessage, error) {
	var analysis json.RawMessage
	err := r.pool.QueryRow(ctx, "SELECT analysis FROM job_analyses WHERE job_id = $1", jobID).Scan(&analysis)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, apperrors.FromDatabase(err)
	}
	return analysis, nil
}

func (r *PgCvRepository) SaveAnalysis(ctx context.Context, jobID uuid.UUID, analysis json.RawMessage, model string) error {
	if _, err := r.pool.Exec(ctx, `INSERT INTO job_analyses (job_id, analysis, model) VALUES ($1, $2, $3)
ON CONFLICT (job_id) DO UPDATE SET analysis = EXCLUDED.analysis, model = EXCLUDED.model, created_at = NOW()`, jobID, analysis, model); err != nil {
		return apperrors.FromDatabase(err)
	}
	return nil
}

func (r *PgCvRepository) Probe(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID) (*StoredProbe, error) {
	var found *StoredProbe
	err := r.run(ctx, ident, func(db DBTX) error {
		var probe StoredProbe
		err := db.QueryRow(ctx, "SELECT fingerprint, status, questions, updated_at FROM probes WHERE "+owner+" AND job_id = $2",
			ident.TenantID, jobID).Scan(&probe.Fingerprint, &probe.Status, &probe.Questions, &probe.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		found = &probe
		return err
	})
	return found, err
}

func (r *PgCvRepository) SaveProbe(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, probe StoredProbe) error {
	if probe.Questions == nil {
		probe.Questions = []models.ProbeQuestion{}
	}
	return r.run(ctx, ident, func(db DBTX) error {
		_, err := db.Exec(ctx, `INSERT INTO probes (customer_id, subject, job_id, fingerprint, status, questions)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (customer_id, job_id) DO UPDATE SET fingerprint = EXCLUDED.fingerprint, status = EXCLUDED.status,
questions = EXCLUDED.questions, updated_at = NOW()`, ident.TenantID, ident.Subject, jobID, probe.Fingerprint, probe.Status, probe.Questions)
		return err
	})
}

func (r *PgCvRepository) Letter(ctx context.Context, ident identity.IdentityContext, cvID uuid.UUID) (*models.Letter, error) {
	var found *models.Letter
	err := r.run(ctx, ident, func(db DBTX) error {
		var letter models.Letter
		err := db.QueryRow(ctx, "SELECT status, recruiter, written, model, refused, reason, limit_until, updated_at FROM letters WHERE "+owner+
			" AND cv_id = $2", ident.TenantID, cvID).Scan(&letter.Status, &letter.Recruiter, &letter.Texts, &letter.Model,
			&letter.Refused, &letter.Reason, &letter.LimitUntil, &letter.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		found = &letter
		return err
	})
	return found, err
}

func (r *PgCvRepository) SaveLetter(ctx context.Context, ident identity.IdentityContext, cvID uuid.UUID, letter models.Letter) error {
	return r.run(ctx, ident, func(db DBTX) error {
		_, err := db.Exec(ctx, `INSERT INTO letters (cv_id, customer_id, subject, status, recruiter, written, model, refused, reason, limit_until)
SELECT id, customer_id, subject, $3, $4, $5, $6, $7, $8, $9 FROM cvs WHERE `+owner+` AND id = $2
ON CONFLICT (cv_id) DO UPDATE SET status = EXCLUDED.status, recruiter = EXCLUDED.recruiter, written = EXCLUDED.written,
model = EXCLUDED.model, refused = EXCLUDED.refused, reason = EXCLUDED.reason, limit_until = EXCLUDED.limit_until, updated_at = NOW()`,
			ident.TenantID, cvID, letter.Status, letter.Recruiter, letter.Texts, letter.Model, letter.Refused, letter.Reason, letter.LimitUntil)
		return err
	})
}

func (r *PgCvRepository) Source(ctx context.Context, ident identity.IdentityContext, cvID uuid.UUID) (*Task, error) {
	var found *Task
	err := r.run(ctx, ident, func(db DBTX) error {
		var (
			task                     Task
			request, profile, jobRaw []byte
		)
		err := db.QueryRow(ctx, "SELECT id, request, profile_snapshot, job_snapshot, created_at FROM cvs WHERE "+owner+" AND id = $2",
			ident.TenantID, cvID).Scan(&task.ID, &request, &profile, &jobRaw, &task.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := task.decode(request, profile, jobRaw); err != nil {
			return err
		}
		if task.Refused, err = refusedTexts(ctx, db, ident.TenantID); err != nil {
			return err
		}
		found = &task
		return nil
	})
	return found, err
}
