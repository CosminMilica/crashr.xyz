// Package repositories holds the persistence contracts and their pgx
// implementations.
//
// A job is either in the catalog (no owner) or added by a person (owned by the
// identity's tenant; subject records who added it). Every query sees the catalog plus the
// caller's own jobs; other people's jobs are never visible. Services depend on
// the interface, so unit tests substitute an in-memory implementation.
package repositories

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"jobs/internal/apperrors"
	"jobs/internal/identity"
	"jobs/internal/models"
)

// JobRepository is the persistence contract for jobs. Get returns nil for a
// job the caller cannot see; Delete removes only the caller's own job.
type JobRepository interface {
	List(ctx context.Context, ident identity.IdentityContext, filter models.JobFilter) ([]models.JobCard, error)
	Count(ctx context.Context, ident identity.IdentityContext, filter models.JobFilter) (int, error)
	Get(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (*models.Job, error)
	Create(ctx context.Context, ident identity.IdentityContext, data models.JobInput, areas, domains []string) (*models.Job, error)
	Delete(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (bool, error)
	SetRequirements(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, data models.RequirementsInput) (*models.Job, error)
	// Unread lists, newest first and at most limit, the open catalog jobs on the rules' requirements with none read,
	// an ad of at least models.UnreadAd characters, and no try to read them within the last week.
	Unread(ctx context.Context, ident identity.IdentityContext, limit int) ([]models.Job, error)
	// ReadTried records a try to read a catalog job's requirements now; false when no catalog job has the id.
	ReadTried(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (bool, error)
}

// ImportStore keeps the jobs the importer reads from company boards.
type ImportStore interface {
	// Import inserts or updates a job its board lists at seen, reopening it if it was closed, and reports what it did.
	// An open job whose ad and listed fields are unchanged is not written (Unchanged), unless it was reread: Seen
	// marks it listed. Requirements read by Claude's analysis are kept while the ad stays the same.
	Import(ctx context.Context, job models.ImportedJob, seen time.Time) (Imported, error)
	// Close closes the open jobs of a board that it last listed before seen, and returns how many.
	Close(ctx context.Context, origin, board string, seen time.Time) (int64, error)
	// Fresh returns the ids of a board's open jobs whose description was read at or after since.
	Fresh(ctx context.Context, origin, board string, since time.Time) (map[string]bool, error)
	// Seen marks a board's jobs as listed at seen, without reading them again.
	Seen(ctx context.Context, origin, board string, ids []string, seen time.Time) error
	// CloseUnlisted closes the open jobs of every board but these, given as platform and board pairs, and the ones
	// followed now, and returns how many: the jobs of a company taken off the list.
	CloseUnlisted(ctx context.Context, origins, boards []string) (int64, error)
	// CloseJobs closes a board's open jobs with these ids or URLs, and returns how many.
	CloseJobs(ctx context.Context, origin, board string, keys []string) (int64, error)
	// CloseExpired closes the open jobs whose last day to apply ended before now, and returns how many.
	CloseExpired(ctx context.Context, now time.Time) (int64, error)
	// CloseStale closes the open jobs no list has shown since before, but those of the platforms kept (which close by
	// their deadline), and returns how many: what a list cut short or a board that keeps failing never closes.
	CloseStale(ctx context.Context, before time.Time, kept []string) (int64, error)
	// Unchecked lists, oldest first and at most most, the links of jobs people added that were not checked since due.
	Unchecked(ctx context.Context, due time.Time, most int) ([]Link, error)
	// Checked records that a person's added job was checked now, and closes it when its link is gone.
	Checked(ctx context.Context, id uuid.UUID, gone bool) error
	// Backfilled reports whether a board's list was read back over its whole window once.
	Backfilled(ctx context.Context, origin, board string) (bool, error)
	// MarkBackfilled records that a board's list was read back over its whole window at.
	MarkBackfilled(ctx context.Context, origin, board string, at time.Time) error
	// LastSeen returns, by platform and board, when a list last showed one of the board's jobs.
	LastSeen(ctx context.Context) (map[BoardKey]time.Time, error)
	// OpenImported lists the open jobs the boards import, by their title and field of work.
	OpenImported(ctx context.Context) ([]ImportedTitle, error)
	// Relabel gives open imported jobs a new field of work, closes the ones in none, and returns how many closed.
	Relabel(ctx context.Context, changes []Relabel) (int64, error)
	// Passed returns, by key, the digest of the listing of a board's jobs passed over at or after since.
	Passed(ctx context.Context, origin, board string, since time.Time) (map[string]string, error)
	// Pass records that a board's job, under these keys and listed as listing, was passed over at, and forgets the
	// board's jobs passed over more than PassedFor before.
	Pass(ctx context.Context, origin, board string, keys []string, listing string, at time.Time) error
}

// PassedFor is how long a job passed over is remembered.
const PassedFor = 30 * 24 * time.Hour

// Imported is what Import did with a job.
type Imported int

const (
	// Unchanged is an open job the board lists as kept: nothing was written.
	Unchanged Imported = iota
	// Updated is a job that changed or reopened.
	Updated
	// Created is a job the store did not have.
	Created
)

// ImportedTitle is an open imported job's title and the field of work it was kept in.
type ImportedTitle struct {
	ID      uuid.UUID
	Origin  string
	Title   string
	Domains []string
	Areas   []string
}

// Relabel is an imported job's field of work under the current title rules; no domain closes it.
type Relabel struct {
	ID      uuid.UUID
	Domains []string
	Areas   []string
}

const (
	jobColumns = "id, title, company, city, country, work_mode, level, years_required, must_have, nice_to_have, " +
		"responsibilities, qualifications, bonuses, about, about_company, product, perks, areas, domains, url, source, read_from, requirements_from, sample, " +
		"customer_id IS NOT NULL, created_at, origin, posted_at, closed_at, closes_at"
	// visible keeps the catalog and the jobs of the $1 tenant.
	visible = "(customer_id IS NULL OR customer_id = $1)"
)

// cardColumns read only what models.CardOf keeps of the ad: its first responsibilities and the start of about.
var cardColumns = "id, title, company, city, country, work_mode, level, years_required, must_have, nice_to_have, " +
	"responsibilities[1:" + strconv.Itoa(models.CardResponsibilities) + "], left(about, " + strconv.Itoa(models.CardAbout) + "), " +
	"areas, domains, url, source, requirements_from, sample, customer_id IS NOT NULL, created_at, origin, posted_at, closed_at, closes_at"

// folded lower-cases a column and removes Romanian diacritics, as
// extract.Fold does in Go.
func folded(column string) string {
	return "lower(translate(" + column + ", 'ĂÂÎȘŞȚŢăâîșşțţ', 'AAISSTTaaisstt'))"
}

// DBTX is the query surface shared by *pgxpool.Pool and pgx.Tx.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Scope runs fn with the connection a caller's queries use.
// NewPgJobRepository runs fn on the pool; a scope may instead open a
// transaction bound to the caller.
type Scope func(ctx context.Context, ident identity.IdentityContext, fn func(DBTX) error) error

// PgJobRepository is the PostgreSQL implementation.
type PgJobRepository struct {
	scope Scope
}

func NewPgJobRepository(pool *pgxpool.Pool) *PgJobRepository {
	return &PgJobRepository{scope: func(_ context.Context, _ identity.IdentityContext, fn func(DBTX) error) error {
		return fn(pool)
	}}
}

// WithScope returns a copy whose queries run through scope.
func (r *PgJobRepository) WithScope(scope Scope) *PgJobRepository {
	scoped := *r
	scoped.scope = scope
	return &scoped
}

// filtered is the WHERE clause and its arguments for a filter, as the caller sees the jobs.
func filtered(ident identity.IdentityContext, filter models.JobFilter) (string, []any) {
	where, args := []string{visible}, []any{ident.TenantID}
	arg := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}
	if filter.Q != "" {
		pattern := arg("%" + likeEscape(filter.Q) + "%")
		where = append(where, fmt.Sprintf("(%[2]s LIKE %[1]s OR %[3]s LIKE %[1]s OR %[4]s LIKE %[1]s)", pattern,
			folded("title"), folded("company"), folded("array_to_string(must_have || nice_to_have, ' ')")))
	}
	if len(filter.Cities) > 0 {
		patterns := make([]string, len(filter.Cities))
		for i, city := range filter.Cities {
			patterns[i] = "%" + likeEscape(city) + "%"
		}
		clause := folded("city") + " LIKE ANY(" + arg(patterns) + ")"
		if filter.IncludeRemote {
			clause = "(" + clause + " OR work_mode = 'remote')"
		}
		where = append(where, clause)
	}
	if filter.Country != "" {
		where = append(where, folded("country")+" = "+arg(filter.Country))
	}
	if len(filter.Areas) > 0 {
		where = append(where, "EXISTS (SELECT 1 FROM unnest(areas) AS area WHERE lower(area) = ANY("+arg(filter.Areas)+"))")
	}
	if len(filter.Domains) > 0 {
		where = append(where, "(domains && "+arg(filter.Domains)+" OR (customer_id IS NOT NULL AND domains = '{}'))")
	}
	if filter.Level != "" {
		where = append(where, "level = "+arg(filter.Level))
	}
	if filter.Platforms != nil {
		where = append(where, "source = 'import' AND (origin, board) IN (SELECT * FROM unnest("+arg(filter.Platforms)+"::text[], "+
			arg(nonNil(filter.Boards))+"::text[]))")
	}
	if len(filter.IDs) > 0 {
		where = append(where, "id = ANY("+arg(filter.IDs)+")")
	} else {
		where = append(where, "closed_at IS NULL")
	}
	return strings.Join(where, " AND "), args
}

func (r *PgJobRepository) List(ctx context.Context, ident identity.IdentityContext, filter models.JobFilter) ([]models.JobCard, error) {
	where, args := filtered(ident, filter)
	limit := ""
	if filter.Limit > 0 {
		args = append(args, filter.Limit)
		limit = fmt.Sprintf(" LIMIT $%d", len(args))
	}
	if filter.Offset > 0 {
		args = append(args, filter.Offset)
		limit += fmt.Sprintf(" OFFSET $%d", len(args))
	}
	var jobs []models.JobCard
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT "+cardColumns+" FROM jobs WHERE "+where+
			" ORDER BY COALESCE(posted_at, created_at) DESC, id"+limit, args...)
		if err != nil {
			return err
		}
		jobs, err = pgx.CollectRows(rows, scanCard)
		return err
	})
	if err != nil {
		return nil, err
	}
	return nonNil(jobs), nil
}

// Count is how many jobs the filter finds, its limit and offset aside.
func (r *PgJobRepository) Count(ctx context.Context, ident identity.IdentityContext, filter models.JobFilter) (int, error) {
	where, args := filtered(ident, filter)
	total := 0
	err := r.run(ctx, ident, func(db DBTX) error {
		return db.QueryRow(ctx, "SELECT count(*) FROM jobs WHERE "+where, args...).Scan(&total)
	})
	return total, err
}

func (r *PgJobRepository) Get(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (*models.Job, error) {
	return r.one(ctx, ident, "SELECT "+jobColumns+" FROM jobs WHERE id = $2 AND "+visible, ident.TenantID, id)
}

func (r *PgJobRepository) Create(ctx context.Context, ident identity.IdentityContext, d models.JobInput, areas, domains []string) (*models.Job, error) {
	return r.one(ctx, ident, "INSERT INTO jobs (customer_id, subject, title, company, city, country, work_mode, level, "+
		"years_required, must_have, nice_to_have, responsibilities, about, url, source, read_from, qualifications, bonuses, "+
		"about_company, perks, areas, domains) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22) "+
		"RETURNING "+jobColumns,
		ident.TenantID, ident.Subject, d.Title, d.Company, d.City, d.Country, d.WorkMode, d.Level, d.YearsRequired,
		nonNil(d.MustHave), nonNil(d.NiceToHave), nonNil(d.Responsibilities), d.About, d.URL, d.Source, d.ReadFrom,
		nonNil(d.Qualifications), nonNil(d.Bonuses), d.AboutCompany, nonNil(d.Perks), nonNil(areas), nonNil(domains))
}

// SetRequirements replaces the requirements of a job the caller sees and marks
// them as read by the analysis; nil when the caller sees no such job. A
// catalog or imported job's ad is the same for everyone, so its analysis is
// shared.
func (r *PgJobRepository) SetRequirements(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, d models.RequirementsInput) (*models.Job, error) {
	return r.one(ctx, ident, "UPDATE jobs SET must_have = $3, nice_to_have = $4, requirements_from = 'analysis' "+
		"WHERE id = $2 AND "+visible+" RETURNING "+jobColumns,
		ident.TenantID, id, nonNil(d.MustHave), nonNil(d.NiceToHave))
}

const unread = "customer_id IS NULL AND closed_at IS NULL AND requirements_from = 'rules' AND must_have = '{}' AND nice_to_have = '{}' " +
	"AND length(about) + length(array_to_string(responsibilities, ' ')) + length(array_to_string(qualifications, ' ')) >= $2 " +
	"AND (read_tried_at IS NULL OR read_tried_at < now() - interval '7 days')"

func (r *PgJobRepository) Unread(ctx context.Context, ident identity.IdentityContext, limit int) ([]models.Job, error) {
	var jobs []models.Job
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT "+jobColumns+" FROM jobs WHERE "+unread+
			" ORDER BY posted_at DESC NULLS LAST, created_at DESC, id LIMIT $1", limit, models.UnreadAd)
		if err != nil {
			return err
		}
		jobs, err = pgx.CollectRows(rows, scanJob)
		return err
	})
	return nonNil(jobs), err
}

func (r *PgJobRepository) ReadTried(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (bool, error) {
	marked := false
	err := r.run(ctx, ident, func(db DBTX) error {
		tag, err := db.Exec(ctx, "UPDATE jobs SET read_tried_at = now() WHERE id = $1 AND customer_id IS NULL", id)
		marked = err == nil && tag.RowsAffected() > 0
		return err
	})
	return marked, err
}

func (r *PgJobRepository) Delete(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (bool, error) {
	removed := false
	err := r.run(ctx, ident, func(db DBTX) error {
		tag, err := db.Exec(ctx, "DELETE FROM jobs WHERE id = $2 AND customer_id = $1", ident.TenantID, id)
		removed = err == nil && tag.RowsAffected() > 0
		return err
	})
	return removed, err
}

// sameAd holds when an imported job's ad is the one last read, or was read before its digest was kept.
const sameAd = "(jobs.ad_hash IS NULL OR jobs.ad_hash = EXCLUDED.ad_hash)"

// unchanged holds when an open imported job already has what the board lists: the same ad, the same requirements unless
// Claude's analysis read them, and the same listed fields.
const unchanged = "jobs.closed_at IS NULL AND jobs.ad_hash IS NOT DISTINCT FROM EXCLUDED.ad_hash " +
	"AND (jobs.requirements_from IS NOT DISTINCT FROM 'analysis' OR (jobs.must_have, jobs.nice_to_have) IS NOT DISTINCT FROM (EXCLUDED.must_have, EXCLUDED.nice_to_have)) " +
	"AND (jobs.title, jobs.company, jobs.city, jobs.country, jobs.work_mode, jobs.level, jobs.years_required, jobs.responsibilities, " +
	"jobs.about, jobs.areas, jobs.domains, jobs.url, jobs.qualifications, jobs.bonuses, jobs.about_company, jobs.perks, jobs.read_from, " +
	"jobs.closes_at) IS NOT DISTINCT FROM (EXCLUDED.title, EXCLUDED.company, EXCLUDED.city, EXCLUDED.country, EXCLUDED.work_mode, " +
	"EXCLUDED.level, EXCLUDED.years_required, EXCLUDED.responsibilities, EXCLUDED.about, EXCLUDED.areas, EXCLUDED.domains, EXCLUDED.url, " +
	"EXCLUDED.qualifications, EXCLUDED.bonuses, EXCLUDED.about_company, EXCLUDED.perks, EXCLUDED.read_from, EXCLUDED.closes_at) " +
	"AND (EXCLUDED.posted_at IS NULL OR jobs.posted_at IS NOT DISTINCT FROM EXCLUDED.posted_at)"

// Import moves a job kept under its FormerID to its ExternalID first, unless a job holds that id already.
func (r *PgJobRepository) Import(ctx context.Context, j models.ImportedJob, seen time.Time) (Imported, error) {
	result := Unchanged
	err := r.run(ctx, identity.IdentityContext{}, func(db DBTX) error {
		if j.FormerID != "" && j.FormerID != j.ExternalID {
			if _, err := db.Exec(ctx, "UPDATE jobs SET external_id = $4 WHERE source = 'import' AND origin = $1 AND board = $2 "+
				"AND external_id = $3 AND NOT EXISTS (SELECT 1 FROM jobs k WHERE k.source = 'import' AND k.origin = $1 "+
				"AND k.board = $2 AND k.external_id = $4)", j.Origin, j.Board, j.FormerID, j.ExternalID); err != nil {
				return err
			}
		}
		var created bool
		err := db.QueryRow(ctx, "INSERT INTO jobs (title, company, city, country, work_mode, level, years_required, must_have, "+
			"nice_to_have, responsibilities, about, areas, url, source, read_from, origin, external_id, board, posted_at, last_seen_at, "+
			"qualifications, bonuses, about_company, perks, read_at, domains, ad_hash, closes_at) "+
			"VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, 'import', $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $19, $24, $25, $26) "+
			"ON CONFLICT (origin, board, external_id) WHERE source = 'import' DO UPDATE SET title = EXCLUDED.title, "+
			"company = EXCLUDED.company, city = EXCLUDED.city, country = EXCLUDED.country, work_mode = EXCLUDED.work_mode, "+
			"level = EXCLUDED.level, years_required = EXCLUDED.years_required, "+
			"must_have = CASE WHEN jobs.requirements_from = 'analysis' AND "+sameAd+" THEN jobs.must_have ELSE EXCLUDED.must_have END, "+
			"nice_to_have = CASE WHEN jobs.requirements_from = 'analysis' AND "+sameAd+" THEN jobs.nice_to_have ELSE EXCLUDED.nice_to_have END, "+
			"requirements_from = CASE WHEN "+sameAd+" THEN jobs.requirements_from ELSE 'rules' END, ad_hash = EXCLUDED.ad_hash, "+
			"read_tried_at = CASE WHEN "+sameAd+" THEN jobs.read_tried_at END, "+
			"responsibilities = EXCLUDED.responsibilities, about = EXCLUDED.about, areas = EXCLUDED.areas, domains = EXCLUDED.domains, url = EXCLUDED.url, "+
			"qualifications = EXCLUDED.qualifications, bonuses = EXCLUDED.bonuses, about_company = EXCLUDED.about_company, perks = EXCLUDED.perks, "+
			"read_from = EXCLUDED.read_from, board = EXCLUDED.board, posted_at = COALESCE(EXCLUDED.posted_at, jobs.posted_at), "+
			"last_seen_at = EXCLUDED.last_seen_at, read_at = EXCLUDED.read_at, closes_at = EXCLUDED.closes_at, closed_at = NULL "+
			"WHERE $27 OR NOT ("+unchanged+") RETURNING xmax = 0",
			j.Title, j.Company, j.City, j.Country, j.WorkMode, j.Level, j.YearsRequired, nonNil(j.MustHave), nonNil(j.NiceToHave),
			nonNil(j.Responsibilities), j.About, nonNil(j.Areas), j.URL, j.ReadFrom, j.Origin, j.ExternalID, j.Board, j.PostedAt, seen,
			nonNil(j.Qualifications), nonNil(j.Bonuses), j.AboutCompany, nonNil(j.Perks), nonNil(j.Domains), j.AdHash, j.ClosesAt, j.Reread,
		).Scan(&created)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return nil
		case err != nil:
			return err
		case created:
			result = Created
		default:
			result = Updated
		}
		return nil
	})
	return result, err
}

func (r *PgJobRepository) Close(ctx context.Context, origin, board string, seen time.Time) (int64, error) {
	var closed int64
	err := r.run(ctx, identity.IdentityContext{}, func(db DBTX) error {
		tag, err := db.Exec(ctx, "UPDATE jobs SET closed_at = now() WHERE source = 'import' AND origin = $1 AND board = $2 "+
			"AND closed_at IS NULL AND last_seen_at < $3", origin, board, seen)
		closed = tag.RowsAffected()
		return err
	})
	return closed, err
}

func (r *PgJobRepository) Fresh(ctx context.Context, origin, board string, since time.Time) (map[string]bool, error) {
	fresh := map[string]bool{}
	err := r.run(ctx, identity.IdentityContext{}, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT external_id, url FROM jobs WHERE source = 'import' AND origin = $1 AND board = $2 "+
			"AND closed_at IS NULL AND read_at >= $3", origin, board, since)
		if err != nil {
			return err
		}
		pairs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) ([2]string, error) {
			var pair [2]string
			return pair, row.Scan(&pair[0], &pair[1])
		})
		for _, pair := range pairs {
			for _, key := range pair {
				if key != "" {
					fresh[key] = true
				}
			}
		}
		return err
	})
	return fresh, err
}

func (r *PgJobRepository) Seen(ctx context.Context, origin, board string, ids []string, seen time.Time) error {
	return r.run(ctx, identity.IdentityContext{}, func(db DBTX) error {
		_, err := db.Exec(ctx, "UPDATE jobs SET last_seen_at = $4 WHERE source = 'import' AND origin = $1 AND board = $2 "+
			"AND (external_id = ANY($3) OR url = ANY($3))", origin, board, nonNil(ids), seen)
		return err
	})
}

func (r *PgJobRepository) CloseUnlisted(ctx context.Context, origins, boards []string) (int64, error) {
	var closed int64
	err := r.run(ctx, identity.IdentityContext{}, func(db DBTX) error {
		tag, err := db.Exec(ctx, "UPDATE jobs SET closed_at = now() WHERE source = 'import' AND closed_at IS NULL "+
			"AND (origin, board) NOT IN (SELECT * FROM unnest($1::text[], $2::text[])) "+
			"AND NOT EXISTS (SELECT 1 FROM followed_boards f WHERE f.platform = jobs.origin AND f.board = jobs.board)",
			nonNil(origins), nonNil(boards))
		closed = tag.RowsAffected()
		return err
	})
	return closed, err
}

func (r *PgJobRepository) CloseJobs(ctx context.Context, origin, board string, keys []string) (int64, error) {
	return r.closing(ctx, "origin = $1 AND board = $2 AND (external_id = ANY($3) OR url = ANY($3))", origin, board, nonNil(keys))
}

func (r *PgJobRepository) CloseExpired(ctx context.Context, now time.Time) (int64, error) {
	return r.closing(ctx, "closes_at < $1", now)
}

func (r *PgJobRepository) CloseStale(ctx context.Context, before time.Time, kept []string) (int64, error) {
	return r.closing(ctx, "COALESCE(last_seen_at, created_at) < $1 AND origin <> ALL($2)", before, nonNil(kept))
}

// BoardKey is a board by its platform and name.
type BoardKey struct{ Platform, Board string }

func (r *PgJobRepository) LastSeen(ctx context.Context) (map[BoardKey]time.Time, error) {
	seen := map[BoardKey]time.Time{}
	err := r.run(ctx, identity.IdentityContext{}, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT origin, board, max(last_seen_at) FROM jobs WHERE source = 'import' "+
			"AND last_seen_at IS NOT NULL GROUP BY origin, board")
		if err != nil {
			return err
		}
		var key BoardKey
		var at time.Time
		_, err = pgx.ForEachRow(rows, []any{&key.Platform, &key.Board, &at}, func() error {
			seen[key] = at
			return nil
		})
		return err
	})
	return seen, err
}

// Link is a job a person added, by its id and the link it was read from.
type Link struct {
	ID  uuid.UUID
	URL string
}

func (r *PgJobRepository) Unchecked(ctx context.Context, due time.Time, most int) ([]Link, error) {
	var links []Link
	err := r.run(ctx, identity.IdentityContext{}, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT id, url FROM jobs_unchecked($1, $2)", due, most)
		if err != nil {
			return err
		}
		links, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Link, error) {
			var link Link
			return link, row.Scan(&link.ID, &link.URL)
		})
		return err
	})
	return nonNil(links), err
}

func (r *PgJobRepository) Checked(ctx context.Context, id uuid.UUID, gone bool) error {
	return r.run(ctx, identity.IdentityContext{}, func(db DBTX) error {
		_, err := db.Exec(ctx, "SELECT jobs_checked($1, $2)", id, gone)
		return err
	})
}

// closing closes the open imported jobs where holds.
func (r *PgJobRepository) closing(ctx context.Context, where string, args ...any) (int64, error) {
	var closed int64
	err := r.run(ctx, identity.IdentityContext{}, func(db DBTX) error {
		tag, err := db.Exec(ctx, "UPDATE jobs SET closed_at = now() WHERE source = 'import' AND closed_at IS NULL AND "+where, args...)
		closed = tag.RowsAffected()
		return err
	})
	return closed, err
}

func (r *PgJobRepository) OpenImported(ctx context.Context) ([]ImportedTitle, error) {
	var open []ImportedTitle
	err := r.run(ctx, identity.IdentityContext{}, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT id, origin, title, domains, areas FROM jobs WHERE source = 'import' AND closed_at IS NULL ORDER BY id")
		if err != nil {
			return err
		}
		open, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (ImportedTitle, error) {
			var job ImportedTitle
			return job, row.Scan(&job.ID, &job.Origin, &job.Title, &job.Domains, &job.Areas)
		})
		return err
	})
	return nonNil(open), err
}

func (r *PgJobRepository) Relabel(ctx context.Context, changes []Relabel) (int64, error) {
	var closed int64
	err := r.run(ctx, identity.IdentityContext{}, func(db DBTX) error {
		for _, change := range changes {
			query := "UPDATE jobs SET domains = $2, areas = $3 WHERE id = $1 AND source = 'import' AND closed_at IS NULL"
			args := []any{change.ID, nonNil(change.Domains), nonNil(change.Areas)}
			if len(change.Domains) == 0 {
				query, args = "UPDATE jobs SET closed_at = now() WHERE id = $1 AND source = 'import' AND closed_at IS NULL", args[:1]
			}
			tag, err := db.Exec(ctx, query, args...)
			if err != nil {
				return err
			}
			if len(change.Domains) == 0 {
				closed += tag.RowsAffected()
			}
		}
		return nil
	})
	return closed, err
}

func (r *PgJobRepository) Passed(ctx context.Context, origin, board string, since time.Time) (map[string]string, error) {
	passed := map[string]string{}
	err := r.run(ctx, identity.IdentityContext{}, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT external_id, listing FROM passed_ads WHERE origin = $1 AND board = $2 AND passed_at >= $3",
			origin, board, since)
		if err != nil {
			return err
		}
		var key, listing string
		_, err = pgx.ForEachRow(rows, []any{&key, &listing}, func() error {
			passed[key] = listing
			return nil
		})
		return err
	})
	return passed, err
}

func (r *PgJobRepository) Pass(ctx context.Context, origin, board string, keys []string, listing string, at time.Time) error {
	return r.run(ctx, identity.IdentityContext{}, func(db DBTX) error {
		if _, err := db.Exec(ctx, "DELETE FROM passed_ads WHERE origin = $1 AND board = $2 AND passed_at < $3", origin, board, at.Add(-PassedFor)); err != nil {
			return err
		}
		_, err := db.Exec(ctx, "INSERT INTO passed_ads (origin, board, external_id, listing, passed_at) "+
			"SELECT DISTINCT $1::text, $2::text, key, $4::text, $5::timestamptz FROM unnest($3::text[]) AS key WHERE key <> '' "+
			"ON CONFLICT (origin, board, external_id) DO UPDATE SET listing = EXCLUDED.listing, passed_at = EXCLUDED.passed_at",
			origin, board, nonNil(keys), listing, at)
		return err
	})
}

func (r *PgJobRepository) Backfilled(ctx context.Context, origin, board string) (bool, error) {
	done := false
	err := r.run(ctx, identity.IdentityContext{}, func(db DBTX) error {
		return db.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM board_backfills WHERE platform = $1 AND board = $2)", origin, board).Scan(&done)
	})
	return done, err
}

func (r *PgJobRepository) MarkBackfilled(ctx context.Context, origin, board string, at time.Time) error {
	return r.run(ctx, identity.IdentityContext{}, func(db DBTX) error {
		_, err := db.Exec(ctx, "INSERT INTO board_backfills (platform, board, done_at) VALUES ($1, $2, $3) "+
			"ON CONFLICT (platform, board) DO UPDATE SET done_at = EXCLUDED.done_at", origin, board, at)
		return err
	})
}

func (r *PgJobRepository) one(ctx context.Context, ident identity.IdentityContext, query string, args ...any) (*models.Job, error) {
	var job *models.Job
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		found, err := pgx.CollectExactlyOneRow(rows, scanJob)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		job = &found
		return nil
	})
	if err != nil {
		return nil, err
	}
	return job, nil
}

// run executes fn through the scope and maps database errors to the RFC-007
// contract.
func (r *PgJobRepository) run(ctx context.Context, ident identity.IdentityContext, fn func(DBTX) error) error {
	if err := r.scope(ctx, ident, fn); err != nil {
		return apperrors.FromDatabase(err)
	}
	return nil
}

func scanJob(row pgx.CollectableRow) (models.Job, error) {
	var j models.Job
	err := row.Scan(&j.ID, &j.Title, &j.Company, &j.City, &j.Country, &j.WorkMode, &j.Level, &j.YearsRequired,
		&j.MustHave, &j.NiceToHave, &j.Responsibilities, &j.Qualifications, &j.Bonuses, &j.About, &j.AboutCompany, &j.Product, &j.Perks, &j.Areas,
		&j.Domains, &j.URL, &j.Source, &j.ReadFrom, &j.RequirementsFrom, &j.Sample, &j.AddedByMe, &j.CreatedAt, &j.Origin, &j.PostedAt, &j.ClosedAt, &j.ClosesAt)
	for _, list := range []*[]string{&j.MustHave, &j.NiceToHave, &j.Responsibilities, &j.Qualifications, &j.Bonuses, &j.Perks, &j.Areas, &j.Domains} {
		*list = nonNil(*list)
	}
	return j, err
}

func scanCard(row pgx.CollectableRow) (models.JobCard, error) {
	var j models.Job
	err := row.Scan(&j.ID, &j.Title, &j.Company, &j.City, &j.Country, &j.WorkMode, &j.Level, &j.YearsRequired,
		&j.MustHave, &j.NiceToHave, &j.Responsibilities, &j.About, &j.Areas, &j.Domains, &j.URL, &j.Source, &j.RequirementsFrom,
		&j.Sample, &j.AddedByMe, &j.CreatedAt, &j.Origin, &j.PostedAt, &j.ClosedAt, &j.ClosesAt)
	for _, list := range []*[]string{&j.MustHave, &j.NiceToHave, &j.Responsibilities, &j.Areas, &j.Domains} {
		*list = nonNil(*list)
	}
	return models.CardOf(j), err
}

// likeEscape makes value match literally inside a LIKE pattern.
func likeEscape(value string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(value)
}

// nonNil keeps empty lists serialised as [] and stored as '{}' rather than NULL.
func nonNil[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}
