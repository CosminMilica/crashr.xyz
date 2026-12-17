package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"jobs/internal/data/repositories"
	"jobs/internal/identity"
	"jobs/internal/models"
	"jobs/internal/tenancy"
	"jobs/tests/testutil"
)

const insightsPath = "/api/v1/insights"

type seededJob struct {
	areas, must, nice []string
	city, level, mode string
	created           time.Time
	posted, closed    *time.Time
	owner             *uuid.UUID
}

func seedJobs(t *testing.T, pool *pgxpool.Pool, jobs ...seededJob) {
	t.Helper()
	for _, j := range jobs {
		source, subject := "catalog", (*string)(nil)
		if j.owner != nil {
			source, subject = "link", new(string)
			*subject = j.owner.String()
		}
		if _, err := pool.Exec(context.Background(), "INSERT INTO jobs (customer_id, subject, title, source, areas, must_have, "+
			"nice_to_have, created_at, posted_at, closed_at, city, level, work_mode) "+
			"VALUES ($1, $2, 'Engineer', $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)",
			j.owner, subject, source, j.areas, nonNil(j.must), nonNil(j.nice), j.created, j.posted, j.closed, j.city, j.level, j.mode); err != nil {
			t.Fatal(err)
		}
	}
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func getInsights(t *testing.T, handler http.Handler, query string) models.Insights {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, insightsPath+query, nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET insights%s: %d %s", query, recorder.Code, recorder.Body.String())
	}
	var insights models.Insights
	if err := json.Unmarshal(recorder.Body.Bytes(), &insights); err != nil {
		t.Fatal(err)
	}
	return insights
}

func skillsOf(insights models.Insights) map[string]models.SkillCount {
	skills := map[string]models.SkillCount{}
	for _, s := range insights.Skills {
		skills[s.Name] = s
	}
	return skills
}

func names[T any](items []T, name func(T) string) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = name(item)
	}
	return out
}

func same(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// marketFixtures are four open catalog jobs, a closed one, and jobs people added, which are never counted.
func marketFixtures(t *testing.T, pool *pgxpool.Pool) {
	now := time.Now()
	days := func(n int) time.Time { return now.AddDate(0, 0, -n) }
	closed := days(3)
	me, other := uuid.MustParse(identity.DevSubject), uuid.New()
	seedJobs(t, pool,
		seededJob{areas: []string{"Backend"}, must: []string{"Go", "PostgreSQL"}, nice: []string{"Docker"}, created: days(1)},
		seededJob{areas: []string{"Backend", "Data"}, must: []string{"Python"}, nice: []string{"go"}, created: days(20)},
		seededJob{areas: []string{"Data"}, must: []string{"PYTHON", "SQL"}, nice: []string{"Go"}, created: days(2)},
		seededJob{areas: []string{"DevOps"}, must: []string{"Docker"}, nice: []string{"Python"}, created: days(40)},
		seededJob{areas: []string{"Backend"}, must: []string{"Go"}, created: days(60), closed: &closed},
		seededJob{areas: []string{"Backend"}, must: []string{"Go", "Python"}, created: now, owner: &me},
		seededJob{areas: []string{"Backend"}, must: []string{"Go", "Rust"}, created: now, owner: &other},
	)
}

func TestInsightsCountTheCatalogOnly(t *testing.T) {
	handler, pool := application(t, isolatedSchema(t))
	empty := getInsights(t, handler, "")
	if empty.Open != 0 || empty.Areas == nil || empty.Skills == nil || empty.Trend == nil || len(empty.Skills) != 0 {
		t.Fatalf("no jobs: %+v", empty)
	}
	marketFixtures(t, pool)

	all := getInsights(t, handler, "")
	if all.Open != 4 || all.New7d != 2 || all.Closed7d != 1 || time.Since(all.AsOf) > time.Minute {
		t.Fatalf("totals count the catalog only: %+v", all)
	}
	if got := names(all.Areas, func(a models.AreaCount) string { return a.Name }); !same(got, []string{"Backend", "Data", "DevOps"}) ||
		all.Areas[0].Open != 2 || all.Areas[0].New7d != 1 || all.Areas[2].Open != 1 || all.Areas[2].New7d != 0 {
		t.Fatalf("areas: %+v", all.Areas)
	}
	if got := names(all.Skills, func(s models.SkillCount) string { return s.Name }); !same(got, []string{"Go", "Python", "Docker", "PostgreSQL", "SQL"}) {
		t.Fatalf("skills group case-insensitively under the most common spelling, open desc then name: %q", got)
	}
	skills := skillsOf(all)
	if s := skills["Go"]; s.Open != 3 || s.Must != 1 || s.Nice != 2 || s.Share != 0.75 || s.New7d != 2 || s.Change30d != nil {
		t.Fatalf("Go: %+v", s)
	}
	if s := skills["Python"]; s.Open != 3 || s.Must != 2 || s.Nice != 1 || s.New7d != 1 {
		t.Fatalf("Python: %+v", s)
	}
	if s := skills["Docker"]; s.Open != 2 || s.Must != 1 || s.Nice != 1 || s.Share != 0.5 {
		t.Fatalf("Docker: %+v", s)
	}
	if len(all.Trend) != 0 {
		t.Fatalf("no snapshots, no trend: %+v", all.Trend)
	}
	if len(all.Titles) != 1 || all.Titles[0] != (models.TitleCount{Name: "Engineer", Open: 4}) {
		t.Fatalf("titles count the open catalog jobs: %+v", all.Titles)
	}

	backend := getInsights(t, handler, "?area=backend")
	if backend.Open != 2 || backend.New7d != 1 || backend.Closed7d != 1 || len(backend.Areas) != 3 {
		t.Fatalf("the area filter scopes everything but areas: %+v", backend)
	}
	if got := names(backend.Skills, func(s models.SkillCount) string { return s.Name }); !same(got, []string{"Go", "Docker", "PostgreSQL", "Python"}) {
		t.Fatalf("backend skills: %q", got)
	}
	if s := skillsOf(backend)["Go"]; s.Open != 2 || s.Must != 1 || s.Nice != 1 || s.Share != 1 {
		t.Fatalf("backend Go: %+v", s)
	}
	if devops := getInsights(t, handler, "?area=devops"); devops.Roles == nil || len(devops.Roles) != 0 || devops.RolesOther != 1 {
		t.Fatalf("one area with families counts the titles in none of them: %+v %d", devops.Roles, devops.RolesOther)
	}
	if len(all.Roles) != 0 || all.RolesOther != 0 {
		t.Fatalf("no area, no roles: %+v %d", all.Roles, all.RolesOther)
	}
	if several := getInsights(t, handler, "?area=DevOps&area=data"); several.Open != 3 || skillsOf(several)["Python"].Share != 1 {
		t.Fatalf("several areas keep the jobs in any: %+v", several)
	}
	if none := getInsights(t, handler, "?area=Sales"); none.Open != 0 || len(none.Skills) != 0 || len(none.Areas) != 3 {
		t.Fatalf("an area with no jobs: %+v", none)
	}
}

func TestInsightsNewJobsAreOpenAndPostedThisWeek(t *testing.T) {
	handler, pool := application(t, isolatedSchema(t))
	now := time.Now()
	days := func(n int) *time.Time { at := now.AddDate(0, 0, -n); return &at }
	seedJobs(t, pool,
		seededJob{areas: []string{"Backend"}, must: []string{"Go"}, created: now, posted: days(30)},
		seededJob{areas: []string{"Backend"}, must: []string{"Go"}, created: *days(20), posted: days(2)},
		seededJob{areas: []string{"Backend"}, must: []string{"Go"}, created: now},
		seededJob{areas: []string{"Backend"}, must: []string{"Go"}, created: now, posted: days(1), closed: days(0)},
	)
	got := getInsights(t, handler, "")
	if got.Open != 3 || got.New7d != 2 || got.Areas[0].New7d != 2 || skillsOf(got)["Go"].New7d != 2 {
		t.Fatalf("new counts open jobs by posted_at, else created_at: %+v", got)
	}
}

func TestInsightsTrendAndChangeFromSnapshots(t *testing.T) {
	handler, pool := application(t, isolatedSchema(t))
	marketFixtures(t, pool)
	year, month, date := time.Now().UTC().Date()
	today := time.Date(year, month, date, 0, 0, 0, 0, time.UTC)
	ago := func(n int) time.Time { return today.AddDate(0, 0, -n) }
	rows := []struct {
		day                     time.Time
		kind, name              string
		open, created, closedTo int
	}{
		{ago(35), "all", "", 10, 1, 0}, {ago(35), "skill", "Go", 9, 0, 0},
		{ago(31), "all", "", 12, 2, 1}, {ago(31), "skill", "go", 1, 0, 0}, {ago(31), "skill", "Python", 5, 0, 0},
		{ago(2), "all", "", 20, 3, 1}, {ago(2), "area", "Backend", 5, 1, 0}, {ago(2), "area", "Data", 4, 2, 1},
		{ago(1), "all", "", 21, 2, 2}, {ago(1), "area", "Backend", 6, 1, 0},
	}
	for _, r := range rows {
		if _, err := pool.Exec(context.Background(), "INSERT INTO job_snapshots (day, kind, name, open, new, closed) VALUES ($1, $2, $3, $4, $5, $6)",
			r.day, r.kind, r.name, r.open, r.created, r.closedTo); err != nil {
			t.Fatal(err)
		}
	}
	day := func(n int) string { return ago(n).Format(time.DateOnly) }

	all := getInsights(t, handler, "")
	if got := names(all.Trend, func(p models.TrendPoint) string { return p.Day }); !same(got, []string{day(35), day(31), day(2), day(1)}) ||
		all.Trend[1] != (models.TrendPoint{Day: day(31), Open: 12, New: 2, Closed: 1}) {
		t.Fatalf("trend is the 'all' rows, oldest first: %+v", all.Trend)
	}
	skills := skillsOf(all)
	if c := skills["Go"].Change30d; c == nil || *c != 2 {
		t.Fatalf("Go's change is against the latest snapshot at least 30 days old: %v", c)
	}
	if c := skills["Python"].Change30d; c == nil || *c != -2 {
		t.Fatalf("Python: %v", c)
	}
	if c := skills["Docker"].Change30d; c != nil {
		t.Fatalf("a skill without a row in that snapshot has no change: %v", *c)
	}
	if recent := getInsights(t, handler, "?days=3"); !same(names(recent.Trend, func(p models.TrendPoint) string { return p.Day }), []string{day(2), day(1)}) {
		t.Fatalf("days bounds the trend: %+v", recent.Trend)
	}
	if today := getInsights(t, handler, "?days=1"); today.Trend == nil || len(today.Trend) != 0 {
		t.Fatalf("no snapshot today: %+v", today.Trend)
	}

	backend := getInsights(t, handler, "?area=BACKEND")
	if len(backend.Trend) != 2 || backend.Trend[0].Open != 5 || backend.Trend[1].Open != 6 || skillsOf(backend)["Go"].Change30d != nil {
		t.Fatalf("one area's trend is its rows, with no change: %+v", backend)
	}
	both := getInsights(t, handler, "?area=backend&area=data")
	if len(both.Trend) != 2 || both.Trend[0] != (models.TrendPoint{Day: day(2), Open: 9, New: 3, Closed: 1}) || both.Trend[1].Open != 6 {
		t.Fatalf("several areas sum their rows: %+v", both.Trend)
	}

	for _, days := range []string{"0", "366", "x"} {
		status, body := testutil.Do(t, handler, http.MethodGet, insightsPath+"?days="+days, nil)
		if status != http.StatusUnprocessableEntity || testutil.ErrorCode(body) != "VALIDATION_FAILED" {
			t.Fatalf("days=%s: %d %v", days, status, body)
		}
	}
}

type snapshotRow struct {
	kind, name          string
	open, created, shut int
}

func snapshotRows(t *testing.T, pool *pgxpool.Pool, day time.Time) map[string]snapshotRow {
	t.Helper()
	rows, err := pool.Query(context.Background(), "SELECT kind, name, open, new, closed FROM job_snapshots WHERE day = $1::date", day)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	found := map[string]snapshotRow{}
	for rows.Next() {
		var r snapshotRow
		if err := rows.Scan(&r.kind, &r.name, &r.open, &r.created, &r.shut); err != nil {
			t.Fatal(err)
		}
		found[r.kind+"/"+r.name] = r
	}
	return found
}

func TestInsightsCountLevelsWorkModesAndCities(t *testing.T) {
	handler, pool := application(t, isolatedSchema(t))
	now := time.Now()
	seedJobs(t, pool,
		seededJob{areas: []string{"DevOps"}, level: "senior", mode: "hybrid", city: "Bucharest", created: now},
		seededJob{areas: []string{"DevOps"}, level: "senior", mode: "remote", city: "Bucuresti", created: now},
		seededJob{areas: []string{"DevOps"}, level: "junior", mode: "hybrid", city: "Bucharest - Iuliu Maniu Boulevard", created: now},
		seededJob{areas: []string{"DevOps"}, mode: "hybrid", city: "Cluj-Napoca", created: now},
		seededJob{areas: []string{"DevOps"}, created: now},
		seededJob{areas: []string{"Backend"}, level: "lead", mode: "onsite", city: "Iasi", created: now},
	)
	got := getInsights(t, handler, "?area=devops")
	wantLevels := []models.TitleCount{{Name: "junior", Open: 1}, {Name: "senior", Open: 2}, {Name: "", Open: 2}}
	wantModes := []models.TitleCount{{Name: "hybrid", Open: 3}, {Name: "", Open: 1}, {Name: "remote", Open: 1}}
	wantCities := []models.TitleCount{{Name: "Bucharest", Open: 3}, {Name: "Cluj-Napoca", Open: 1}}
	for name, pair := range map[string][2][]models.TitleCount{"levels": {got.Levels, wantLevels}, "work modes": {got.WorkModes, wantModes}, "cities": {got.Cities, wantCities}} {
		if len(pair[0]) != len(pair[1]) {
			t.Fatalf("%s: %+v", name, pair[0])
		}
		for i := range pair[1] {
			if pair[0][i] != pair[1][i] {
				t.Fatalf("%s %d: got %+v, want %+v", name, i, pair[0][i], pair[1][i])
			}
		}
	}
}

func TestInsightsSkillChangesForOneArea(t *testing.T) {
	handler, pool := application(t, isolatedSchema(t))
	marketFixtures(t, pool)
	year, month, date := time.Now().UTC().Date()
	today := time.Date(year, month, date, 0, 0, 0, 0, time.UTC)
	ago := func(n int) time.Time { return today.AddDate(0, 0, -n) }
	for _, r := range []struct {
		day              time.Time
		kind, area, name string
		open             int
	}{
		{ago(31), "all", "", "", 10}, {ago(31), "skill", "Backend", "Go", 1},
		{ago(8), "all", "", "", 12}, {ago(8), "skill", "Backend", "Go", 3}, {ago(8), "skill", "", "Go", 1},
	} {
		if _, err := pool.Exec(context.Background(), "INSERT INTO job_snapshots (day, kind, area, name, open, new, closed) "+
			"VALUES ($1, $2, $3, $4, $5, 0, 0)", r.day, r.kind, r.area, r.name, r.open); err != nil {
			t.Fatal(err)
		}
	}
	backend := skillsOf(getInsights(t, handler, "?area=backend"))["Go"]
	if backend.Change30d == nil || *backend.Change30d != 1 || backend.Change7d == nil || *backend.Change7d != -1 {
		t.Fatalf("one area's skill changes are against its own rows: %+v", backend)
	}
	all := skillsOf(getInsights(t, handler, ""))["Go"]
	if all.Change7d == nil || *all.Change7d != 2 || all.Change30d != nil {
		t.Fatalf("without an area, against the rows of every job: %+v", all)
	}
	if several := skillsOf(getInsights(t, handler, "?area=backend&area=data"))["Go"]; several.Change7d != nil || several.Change30d != nil {
		t.Fatalf("several areas have no change: %+v", several)
	}
}

func TestSnapshotsAreIdempotent(t *testing.T) {
	ctx := context.Background()
	schema := migrated(t)
	seeder, err := pgxpool.New(ctx, schema.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(seeder.Close)
	year, month, date := time.Now().UTC().Date()
	day := time.Date(year, month, date, 0, 0, 0, 0, time.UTC)
	at := func(minutes int) time.Time { return day.Add(time.Duration(minutes) * time.Minute) }
	closedToday, closedBefore := at(2), day.AddDate(0, 0, -5)
	me := uuid.New()
	seedJobs(t, seeder,
		seededJob{areas: []string{"Backend"}, must: []string{"Go"}, created: at(1)},
		seededJob{areas: []string{"Backend"}, must: []string{"go"}, created: day.AddDate(0, 0, -10)},
		seededJob{areas: []string{"Data"}, must: []string{"Go"}, nice: []string{"Rust"}, created: day.AddDate(0, 0, -10)},
		seededJob{areas: []string{"Data"}, must: []string{"Rust"}, created: day.AddDate(0, 0, -10), closed: &closedToday},
		seededJob{areas: []string{"Data"}, must: []string{"Go"}, created: day.AddDate(0, 0, -20), closed: &closedBefore},
		seededJob{areas: []string{"Backend"}, must: []string{"Go", "Rust"}, created: at(1), owner: &me},
	)

	// The superuser bypasses row-level security, so it shows the writer leaves a person's jobs out by itself; the
	// importer's role, under row-level security, writes the same rows.
	writers := []*repositories.PgInsightRepository{repositories.NewPgInsightRepository(seeder), repositories.NewPgInsightRepository(asAppRole(t, schema))}
	snapshots := writers[1]
	want := map[string]snapshotRow{
		"all/":         {"all", "", 3, 1, 1},
		"area/Backend": {"area", "Backend", 2, 1, 0},
		"area/Data":    {"area", "Data", 1, 0, 1},
		"skill/Go":     {"skill", "Go", 3, 1, 0},
	}
	for _, writer := range writers {
		if err := writer.Snapshot(ctx, day.Add(12*time.Hour)); err != nil {
			t.Fatalf("snapshot: %v", err)
		}
		if got := snapshotRows(t, seeder, day); !sameRows(got, want) {
			t.Fatalf("snapshot rows (a person's job and skills under 3 open jobs left out): %+v", got)
		}
	}

	versions := func() string {
		t.Helper()
		var xmins string
		if err := seeder.QueryRow(ctx, "SELECT string_agg(xmin::text, ',' ORDER BY kind, area, name) FROM job_snapshots WHERE day = $1::date",
			day).Scan(&xmins); err != nil {
			t.Fatal(err)
		}
		return xmins
	}
	before := versions()
	if err := snapshots.Snapshot(ctx, day.Add(12*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if after := versions(); after != before || !sameRows(snapshotRows(t, seeder, day), want) {
		t.Fatalf("rows whose counts did not change are not written again: %s → %s", before, after)
	}

	if _, err := seeder.Exec(ctx, "UPDATE jobs SET closed_at = $1 WHERE must_have = '{go}'", at(3)); err != nil {
		t.Fatal(err)
	}
	if err := snapshots.Snapshot(ctx, day.Add(13*time.Hour)); err != nil {
		t.Fatal(err)
	}
	got := snapshotRows(t, seeder, day)
	if _, kept := got["skill/Go"]; kept || got["all/"] != (snapshotRow{"all", "", 2, 1, 2}) || len(got) != 3 {
		t.Fatalf("writing again replaces the day's rows and drops the ones no longer counted: %+v", got)
	}
	if yesterday := snapshotRows(t, seeder, day.AddDate(0, 0, -1)); len(yesterday) != 0 {
		t.Fatalf("no backfill: %+v", yesterday)
	}
}

func sameRows(got, want map[string]snapshotRow) bool {
	if len(got) != len(want) {
		return false
	}
	for key, row := range want {
		if got[key] != row {
			return false
		}
	}
	return true
}

func TestSnapshotsCountSkillsPerArea(t *testing.T) {
	ctx := context.Background()
	schema := migrated(t)
	pool, err := pgxpool.New(ctx, schema.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	now := time.Now()
	seedJobs(t, pool,
		seededJob{areas: []string{"Backend"}, must: []string{"Go"}, created: now},
		seededJob{areas: []string{"Backend", "Data"}, must: []string{"Go"}, created: now},
		seededJob{areas: []string{"Backend"}, nice: []string{"go"}, created: now},
	)
	if err := repositories.NewPgInsightRepository(pool).Snapshot(ctx, now); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	rows, err := pool.Query(ctx, "SELECT area, open FROM job_snapshots WHERE kind = 'skill' AND name = 'Go'")
	if err != nil {
		t.Fatal(err)
	}
	var area string
	var open int
	if _, err := pgx.ForEachRow(rows, []any{&area, &open}, func() error { counts[area] = open; return nil }); err != nil {
		t.Fatal(err)
	}
	if len(counts) != 2 || counts[""] != 3 || counts["Backend"] != 3 {
		t.Fatalf("skill rows over every job and per area with at least 3 open jobs: %v", counts)
	}
}

func TestInsightsCountPostingsPerDay(t *testing.T) {
	handler, pool := application(t, isolatedSchema(t))
	year, month, date := time.Now().UTC().Date()
	today := time.Date(year, month, date, 12, 0, 0, 0, time.UTC)
	on := func(n int) *time.Time { at := today.AddDate(0, 0, -n); return &at }
	me := uuid.MustParse(identity.DevSubject)
	seedJobs(t, pool,
		seededJob{areas: []string{"DevOps"}, created: today, posted: on(0)},
		seededJob{areas: []string{"DevOps"}, created: today, posted: on(2)},
		seededJob{areas: []string{"DevOps"}, created: today, posted: on(2), closed: on(1)},
		seededJob{areas: []string{"DevOps"}, created: *on(1)},
		seededJob{areas: []string{"DevOps"}, created: today, posted: on(20)},
		seededJob{areas: []string{"Backend"}, created: today, posted: on(2)},
		seededJob{areas: []string{"DevOps"}, created: today, posted: on(2), owner: &me},
	)
	got := getInsights(t, handler, "?area=devops&days=3")
	day := func(n int) string { return on(n).Format(time.DateOnly) }
	want := []models.PostingPoint{{Day: day(2), New: 2}, {Day: day(1), New: 1}, {Day: day(0), New: 1}}
	if len(got.Postings) != len(want) {
		t.Fatalf("one point per day of the window: %+v", got.Postings)
	}
	for i := range want {
		if got.Postings[i] != want[i] {
			t.Fatalf("day %d: got %+v, want %+v (closed jobs count, other areas and people's jobs do not)", i, got.Postings[i], want[i])
		}
	}
	if all := getInsights(t, handler, ""); len(all.Postings) != 90 || all.Postings[87].New != 3 {
		t.Fatalf("90 days by default, every area: %d points, %+v", len(all.Postings), all.Postings[87])
	}
}

// GET /insights reads through one read-only REPEATABLE READ transaction bound to the caller's tenant.
func TestInsightsReadOneSnapshot(t *testing.T) {
	ctx := context.Background()
	schema := migrated(t)
	pool := asAppRole(t, schema)
	scope := tenancy.Scope(repositories.ConsistentReads{Pool: pool}, tenancy.NewResolver(tenancy.DefaultSettings(), tenancy.VerifiedClaims))
	ana := identity.New(uuid.New(), "ana")
	var isolation, readOnly, tenant string
	if err := scope(ctx, ana, func(db repositories.DBTX) error {
		return db.QueryRow(ctx, "SELECT current_setting('transaction_isolation'), current_setting('transaction_read_only'), "+
			"current_setting('app.current_tenant', true)").Scan(&isolation, &readOnly, &tenant)
	}); err != nil {
		t.Fatal(err)
	}
	if isolation != "repeatable read" || readOnly != "on" || tenant != ana.TenantID.String() {
		t.Fatalf("isolation %q, read only %q, tenant %q", isolation, readOnly, tenant)
	}
	insights, err := repositories.NewPgInsightRepository(pool).WithScope(scope).Insights(ctx, ana, models.InsightQuery{Areas: []string{}, Limit: 10,
		Since: time.Now().AddDate(0, 0, -7), From: time.Now().AddDate(0, 0, -30)})
	if err != nil || insights.Open != 0 {
		t.Fatalf("insights in a read-only snapshot: %+v %v", insights, err)
	}
}
