package repositories

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"jobs/internal/apperrors"
	"jobs/internal/identity"
	"jobs/internal/models"
)

// InsightRepository counts the catalog jobs for GET /insights; a person's added jobs are never counted.
type InsightRepository interface {
	Insights(ctx context.Context, ident identity.IdentityContext, query models.InsightQuery) (*models.InsightCounts, error)
}

// SnapshotMin is the fewest open jobs a skill needs to get a snapshot row.
const SnapshotMin = 3

// PgInsightRepository is the PostgreSQL implementation; it also writes the daily job_snapshots.
type PgInsightRepository struct {
	scope Scope
}

func NewPgInsightRepository(pool *pgxpool.Pool) *PgInsightRepository {
	return &PgInsightRepository{scope: func(_ context.Context, _ identity.IdentityContext, fn func(DBTX) error) error {
		return fn(pool)
	}}
}

// WithScope returns a copy whose queries run through scope.
func (r *PgInsightRepository) WithScope(scope Scope) *PgInsightRepository {
	scoped := *r
	scoped.scope = scope
	return &scoped
}

// inAreas keeps the catalog jobs in any of the $1 areas (lower-cased), or every catalog job when $1 is empty.
const inAreas = "customer_id IS NULL AND (cardinality($1::text[]) = 0 OR " +
	"EXISTS (SELECT 1 FROM unnest(areas) AS area WHERE lower(area) = ANY($1::text[])))"

// posted is when a job was posted: the board's date, or when crashr first saw it.
const posted = "COALESCE(posted_at, created_at)"

// skillNames is each lower-cased skill of the jobs in scope with its most common spelling; on a tie, capitals first.
const skillNames = "names AS (SELECT DISTINCT ON (lower(skill)) lower(skill) AS key, skill AS name " +
	"FROM (SELECT unnest(must_have || nice_to_have) AS skill FROM scoped) AS s GROUP BY skill ORDER BY lower(skill), count(*) DESC, skill COLLATE \"C\")"

const (
	totalsQuery = "SELECT count(*) FILTER (WHERE closed_at IS NULL), count(*) FILTER (WHERE closed_at IS NULL AND " + posted + " >= $2), " +
		"count(*) FILTER (WHERE closed_at >= $2) FROM jobs WHERE " + inAreas
	areasQuery = "SELECT area, count(*) AS open, count(*) FILTER (WHERE " + posted + " >= $1) " +
		"FROM jobs, unnest(areas) AS area WHERE customer_id IS NULL AND closed_at IS NULL " +
		"GROUP BY area ORDER BY open DESC, area"
	skillsQuery = "WITH scoped AS (SELECT id, must_have, nice_to_have, true AS open, " + posted + " >= $2 AS fresh " +
		"FROM jobs WHERE " + inAreas + " AND closed_at IS NULL), " +
		"mentions AS (SELECT id, open, fresh, skill, true AS must FROM scoped, unnest(must_have) AS skill " +
		"UNION ALL SELECT id, open, fresh, skill, false FROM scoped, unnest(nice_to_have) AS skill), " +
		"per_job AS (SELECT lower(skill) AS key, id, bool_and(open) AS open, bool_and(fresh) AS fresh, bool_or(must) AS must " +
		"FROM mentions GROUP BY 1, 2), " + skillNames + " " +
		"SELECT n.name, count(*) FILTER (WHERE p.open AND p.must), count(*) FILTER (WHERE p.open AND NOT p.must), " +
		"count(*) FILTER (WHERE p.fresh) FROM per_job p JOIN names n USING (key) GROUP BY n.name " +
		"HAVING count(*) FILTER (WHERE p.open) > 0 ORDER BY count(*) FILTER (WHERE p.open) DESC, n.name LIMIT $3"
	// openJobsQuery counts the scope's open jobs by title, city, level and work mode, one grouping at a time; the first
	// column says which: 3 title, 5 city, 6 level, 7 work mode.
	openJobsQuery = "SELECT GROUPING(title, COALESCE(city, ''), COALESCE(level, '')), " +
		"title, COALESCE(city, ''), COALESCE(level, ''), COALESCE(work_mode, ''), count(*) FROM jobs WHERE " + inAreas +
		" AND closed_at IS NULL GROUP BY GROUPING SETS ((title), (COALESCE(city, '')), (COALESCE(level, '')), (COALESCE(work_mode, '')))"
	pastDayQuery    = "SELECT max(day) FROM job_snapshots WHERE kind = 'all' AND day <= $1::date"
	pastSkillsQuery = "SELECT lower(name), open FROM job_snapshots WHERE kind = 'skill' AND lower(area) = $2 AND day = $1::date"
	postingsQuery   = "SELECT to_char((" + posted + " AT TIME ZONE 'UTC')::date, 'YYYY-MM-DD'), count(*) FROM jobs WHERE " + inAreas +
		" AND " + posted + " >= $2 GROUP BY 1"
	trendAllQuery = "SELECT day, sum(open), sum(new), sum(closed) FROM job_snapshots WHERE kind = 'all' AND day >= $1::date " +
		"GROUP BY day ORDER BY day"
	trendAreasQuery = "SELECT day, sum(open), sum(new), sum(closed) FROM job_snapshots WHERE kind = 'area' AND day >= $2::date " +
		"AND lower(name) = ANY($1::text[]) GROUP BY day ORDER BY day"
)

// Insights runs every count through one scope, so they read the same jobs.
func (r *PgInsightRepository) Insights(ctx context.Context, ident identity.IdentityContext, q models.InsightQuery) (*models.InsightCounts, error) {
	counts := &models.InsightCounts{}
	areas := nonNil(q.Areas)
	err := r.run(ctx, ident, func(db DBTX) error {
		if err := db.QueryRow(ctx, totalsQuery, areas, q.Since).Scan(&counts.Open, &counts.New, &counts.Closed); err != nil {
			return err
		}
		rows, err := db.Query(ctx, areasQuery, q.Since)
		if err != nil {
			return err
		}
		if counts.Areas, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.AreaCount, error) {
			var a models.AreaCount
			return a, row.Scan(&a.Name, &a.Open, &a.New7d)
		}); err != nil {
			return err
		}
		if rows, err = db.Query(ctx, skillsQuery, areas, q.Since, q.Limit); err != nil {
			return err
		}
		if counts.Skills, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.SkillCount, error) {
			var s models.SkillCount
			return s, row.Scan(&s.Name, &s.Must, &s.Nice, &s.New7d)
		}); err != nil {
			return err
		}
		if counts.Past, err = pastSkills(ctx, db, q.Past, q.PastArea); err != nil {
			return err
		}
		if counts.Past7, err = pastSkills(ctx, db, q.Past7, q.PastArea); err != nil {
			return err
		}
		if rows, err = db.Query(ctx, openJobsQuery, areas); err != nil {
			return err
		}
		var grouping, n int
		var title, city, level, mode *string
		if _, err = pgx.ForEachRow(rows, []any{&grouping, &title, &city, &level, &mode, &n}, func() error {
			switch grouping {
			case 3:
				counts.Titles = repeat(counts.Titles, title, n)
			case 5:
				counts.Cities = repeat(counts.Cities, city, n)
			case 6:
				counts.Levels = repeat(counts.Levels, level, n)
			default:
				counts.WorkModes = repeat(counts.WorkModes, mode, n)
			}
			return nil
		}); err != nil {
			return err
		}
		if rows, err = db.Query(ctx, postingsQuery, areas, q.From); err != nil {
			return err
		}
		counts.Postings = map[string]int{}
		var postedOn string
		var posted int
		if _, err = pgx.ForEachRow(rows, []any{&postedOn, &posted}, func() error {
			counts.Postings[postedOn] = posted
			return nil
		}); err != nil {
			return err
		}
		if len(areas) == 0 {
			rows, err = db.Query(ctx, trendAllQuery, q.From)
		} else {
			rows, err = db.Query(ctx, trendAreasQuery, areas, q.From)
		}
		if err != nil {
			return err
		}
		counts.Trend, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.TrendPoint, error) {
			var p models.TrendPoint
			var day time.Time
			err := row.Scan(&day, &p.Open, &p.New, &p.Closed)
			p.Day = day.Format(time.DateOnly)
			return p, err
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	counts.Areas, counts.Skills, counts.Trend = nonNil(counts.Areas), nonNil(counts.Skills), nonNil(counts.Trend)
	return counts, nil
}

// repeat appends value n times: the counts keep one value per open job.
func repeat(values []string, value *string, n int) []string {
	text := ""
	if value != nil {
		text = *value
	}
	return append(values, slices.Repeat([]string{text}, n)...)
}

// pastSkills is the skills' open jobs in the area (” for all) in the latest snapshot on or before day, or nil
// without one.
func pastSkills(ctx context.Context, db DBTX, day time.Time, area string) (map[string]int, error) {
	if day.IsZero() {
		return nil, nil
	}
	var found *time.Time
	if err := db.QueryRow(ctx, pastDayQuery, day).Scan(&found); err != nil || found == nil {
		return nil, err
	}
	rows, err := db.Query(ctx, pastSkillsQuery, *found, area)
	if err != nil {
		return nil, err
	}
	past := map[string]int{}
	var name string
	var open int
	_, err = pgx.ForEachRow(rows, []any{&name, &open}, func() error {
		past[name] = open
		return nil
	})
	return past, err
}

// snapshotQuery writes the $1 day's rows from the catalog jobs open now, posted ($2 to $3) or closed that day, with
// the skills counted over every job (area ”) and per area, and removes the day's rows it no longer counts. A row whose
// counts did not change is not written again.
const snapshotQuery = "WITH scoped AS (SELECT id, areas, must_have, nice_to_have, closed_at IS NULL AS open, " +
	"closed_at IS NULL AND " + posted + " >= $2 AND " + posted + " < $3 AS new, " +
	"COALESCE(closed_at >= $2 AND closed_at < $3, false) AS closed " +
	"FROM jobs WHERE customer_id IS NULL AND (closed_at IS NULL OR closed_at >= $2 AND closed_at < $3)), " +
	"skills AS (SELECT lower(skill) AS key, id, bool_and(open) AS open, bool_and(new) AS new, bool_and(closed) AS closed " +
	"FROM (SELECT id, open, new, closed, unnest(must_have || nice_to_have) AS skill FROM scoped) AS s GROUP BY 1, 2), " +
	skillNames + ", " +
	"counted AS (SELECT 'all' AS kind, '' AS area, '' AS name, count(*) FILTER (WHERE open) AS open, " +
	"count(*) FILTER (WHERE new) AS new, count(*) FILTER (WHERE closed) AS closed FROM scoped " +
	"UNION ALL SELECT 'area', '', area, count(*) FILTER (WHERE open), count(*) FILTER (WHERE new), count(*) FILTER (WHERE closed) " +
	"FROM scoped, unnest(areas) AS area GROUP BY area " +
	"UNION ALL SELECT 'skill', '', n.name, count(*) FILTER (WHERE s.open), count(*) FILTER (WHERE s.new), " +
	"count(*) FILTER (WHERE s.closed) FROM skills s JOIN names n USING (key) GROUP BY n.name HAVING count(*) FILTER (WHERE s.open) >= $4 " +
	"UNION ALL SELECT 'skill', a.area, n.name, count(*) FILTER (WHERE s.open), count(*) FILTER (WHERE s.new), " +
	"count(*) FILTER (WHERE s.closed) FROM skills s JOIN names n USING (key) JOIN scoped j ON j.id = s.id " +
	"CROSS JOIN LATERAL unnest(j.areas) AS a(area) GROUP BY a.area, n.name HAVING count(*) FILTER (WHERE s.open) >= $4), " +
	"written AS (INSERT INTO job_snapshots (day, kind, area, name, open, new, closed) " +
	"SELECT $1::date, kind, area, name, open, new, closed FROM counted ON CONFLICT (day, kind, area, name) " +
	"DO UPDATE SET open = EXCLUDED.open, new = EXCLUDED.new, closed = EXCLUDED.closed " +
	"WHERE (job_snapshots.open, job_snapshots.new, job_snapshots.closed) IS DISTINCT FROM (EXCLUDED.open, EXCLUDED.new, EXCLUDED.closed)) " +
	"DELETE FROM job_snapshots s WHERE s.day = $1::date AND NOT EXISTS " +
	"(SELECT 1 FROM counted c WHERE c.kind = s.kind AND c.area = s.area AND c.name = s.name)"

// Snapshot writes the job_snapshots rows of now's UTC day; writing them again the same day replaces them.
func (r *PgInsightRepository) Snapshot(ctx context.Context, now time.Time) error {
	year, month, date := now.UTC().Date()
	day := time.Date(year, month, date, 0, 0, 0, 0, time.UTC)
	return r.run(ctx, identity.IdentityContext{}, func(db DBTX) error {
		_, err := db.Exec(ctx, snapshotQuery, day, day, day.AddDate(0, 0, 1), SnapshotMin)
		return err
	})
}

func (r *PgInsightRepository) run(ctx context.Context, ident identity.IdentityContext, fn func(DBTX) error) error {
	if err := r.scope(ctx, ident, fn); err != nil {
		return apperrors.FromDatabase(err)
	}
	return nil
}
