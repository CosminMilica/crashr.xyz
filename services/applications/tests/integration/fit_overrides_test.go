package integration_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"applications/internal/apperrors"
	"applications/internal/data/repositories"
	"applications/internal/identity"
	"applications/internal/models"
	"applications/migrations"
	"applications/tests/testutil"
)

func fitScore(value, version int, fit float64) models.Score {
	return models.Score{Score: &value, ScoreVersion: &version, Fit: &fit}
}

func overrideJobs(items []models.FitOverride) []uuid.UUID {
	var jobs []uuid.UUID
	for _, item := range items {
		jobs = append(jobs, item.JobID)
	}
	return jobs
}

func TestFitOverridesAgainstPostgres(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	repo := repositories.NewPgApplicationRepository(pool).WithScope(bindTenant(pool))
	me, colleague := identity.New(uuid.New(), uuid.NewString()), identity.New(uuid.New(), uuid.NewString())
	ctx := context.Background()
	first, second := uuid.New(), uuid.New()

	if items, err := repo.FitOverrides(ctx, me); err != nil || items == nil || len(items) != 0 {
		t.Fatalf("none yet: %v %v", items, err)
	}
	kept, err := repo.PutFitOverride(ctx, me, first, 3.2, 4)
	if err != nil || kept.JobID != first || kept.Fit != 3.2 || kept.ScoreVersion != 4 || kept.KeptAt.IsZero() {
		t.Fatalf("keep anyway: %+v %v", kept, err)
	}
	if _, err := repo.PutFitOverride(ctx, me, second, 2.5, 4); err != nil {
		t.Fatal(err)
	}
	again, err := repo.PutFitOverride(ctx, me, first, 3.6, 5)
	if err != nil || again.Fit != 3.6 || again.ScoreVersion != 5 || !again.KeptAt.After(kept.KeptAt) {
		t.Fatalf("keeping again replaces the fit, the version and the time: %+v %v", again, err)
	}
	if _, err := repo.PutFitOverride(ctx, colleague, second, 1.0, 4); err != nil {
		t.Fatal(err)
	}
	items, err := repo.FitOverrides(ctx, me)
	if err != nil || !slices.Equal(overrideJobs(items), []uuid.UUID{first, second}) || items[0].Fit != 3.6 || items[1].Fit != 2.5 {
		t.Fatalf("most recent first: %+v %v", items, err)
	}
	for range 2 {
		if err := repo.DeleteFitOverride(ctx, me, first); err != nil {
			t.Fatalf("delete, also when there is none: %v", err)
		}
	}
	if items, _ := repo.FitOverrides(ctx, me); !slices.Equal(overrideJobs(items), []uuid.UUID{second}) {
		t.Fatalf("after delete: %+v", items)
	}
	if items, _ := repo.FitOverrides(ctx, colleague); len(items) != 1 || items[0].Fit != 1.0 {
		t.Fatalf("a colleague's override is their own: %+v", items)
	}
	for _, refused := range []struct {
		fit     float64
		version int
	}{{0.9, 4}, {5.1, 4}, {3.0, 0}} {
		if _, err := repo.PutFitOverride(ctx, me, uuid.New(), refused.fit, refused.version); apperrors.As(err).Code != apperrors.ConstraintViolation {
			t.Fatalf("the database refuses %+v: %v", refused, err)
		}
	}

	pool.Close()
	for name, call := range map[string]func() error{
		"list":   func() error { _, err := repo.FitOverrides(ctx, me); return err },
		"put":    func() error { _, err := repo.PutFitOverride(ctx, me, first, 3, 4); return err },
		"delete": func() error { return repo.DeleteFitOverride(ctx, me, first) },
	} {
		if err := call(); err == nil {
			t.Fatalf("%s on a closed pool must fail", name)
		}
	}
}

func TestFitStaysWithTheDecision(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	repo := repositories.NewPgApplicationRepository(pool).WithScope(bindTenant(pool))
	me := identity.New(uuid.New(), uuid.NewString())
	ctx := context.Background()
	job, skipped := uuid.New(), uuid.New()

	saved, err := repo.Put(ctx, me, job, models.StatusChange{Status: "saved", Score: fitScore(72, 4, 3.8)})
	if err != nil || saved.Fit == nil || *saved.Fit != 3.8 {
		t.Fatalf("saved with its fit: %+v %v", saved, err)
	}
	applied, err := repo.Put(ctx, me, job, models.StatusChange{Status: "applied", Score: fitScore(90, 5, 4.5)})
	if err != nil || *applied.Fit != 3.8 || *applied.ScoreVersion != 4 {
		t.Fatalf("a later status keeps the fit of the save: %+v %v", applied, err)
	}
	if list, err := repo.List(ctx, me); err != nil || *list[0].Fit != 3.8 {
		t.Fatalf("the list carries the fit: %+v %v", list, err)
	}
	resaved, err := repo.Put(ctx, me, job, models.StatusChange{Status: "saved", Score: scoreOf(64, 5)})
	if err != nil || resaved.Fit != nil || *resaved.ScoreVersion != 5 {
		t.Fatalf("saving again with a score but no fit clears the old fit: %+v %v", resaved, err)
	}
	if unscored := put(t, repo, me, uuid.New(), "saved"); unscored.Fit != nil {
		t.Fatalf("no fit without one: %+v", unscored)
	}

	skipFit := func() *float64 {
		t.Helper()
		var fit *float64
		if err := pool.QueryRow(ctx, "SELECT fit FROM skips WHERE job_id = $1", skipped).Scan(&fit); err != nil {
			t.Fatal(err)
		}
		return fit
	}
	if err := repo.Skip(ctx, me, skipped, fitScore(31, 4, 1.6)); err != nil {
		t.Fatal(err)
	}
	if fit := skipFit(); fit == nil || *fit != 1.6 {
		t.Fatalf("skipped with its fit: %v", fit)
	}
	if err := repo.Skip(ctx, me, skipped, models.Score{}); err != nil {
		t.Fatal(err)
	}
	if fit := skipFit(); fit == nil || *fit != 1.6 {
		t.Fatalf("skipping again without a score keeps the fit: %v", fit)
	}

	for _, tc := range []struct{ check, statement string }{
		{"ck_applications_fit", "INSERT INTO applications (customer_id, subject, job_id, status, fit) VALUES ($1, 's', $2, 'saved', 3.0)"},
		{"ck_applications_fit", "INSERT INTO applications (customer_id, subject, job_id, status, score, score_version, fit) VALUES ($1, 's', $2, 'saved', 50, 4, 0.5)"},
		{"ck_applications_fit", "INSERT INTO applications (customer_id, subject, job_id, status, score, score_version, fit) VALUES ($1, 's', $2, 'saved', 50, 4, 5.5)"},
		{"ck_skips_fit", "INSERT INTO skips (customer_id, subject, job_id, fit) VALUES ($1, 's', $2, 3.0)"},
		{"ck_skips_fit", "INSERT INTO skips (customer_id, subject, job_id, score, score_version, fit) VALUES ($1, 's', $2, 50, 4, 5.5)"},
	} {
		if _, err := pool.Exec(ctx, tc.statement, me.TenantID, uuid.New()); err == nil || !strings.Contains(err.Error(), tc.check) {
			t.Fatalf("%s refuses %q: %v", tc.check, tc.statement, err)
		}
	}
}

func TestFitOverrideRoutesUseRealPostgres(t *testing.T) {
	handler, _ := application(t, isolatedSchema(t))
	job := uuid.NewString()
	status, kept := testutil.Do(t, handler, http.MethodPut, "/api/v1/fit-overrides/"+job, map[string]any{"fit": 3.5, "score_version": 4})
	if status != http.StatusOK || kept["job_id"] != job || kept["fit"] != 3.5 || kept["score_version"] != float64(4) || kept["kept_at"] == nil {
		t.Fatalf("PUT: %d %v", status, kept)
	}
	if _, list := testutil.Do(t, handler, http.MethodGet, "/api/v1/fit-overrides", nil); len(list["items"].([]any)) != 1 {
		t.Fatalf("GET: %v", list)
	}
	if status, _ := testutil.Do(t, handler, http.MethodDelete, "/api/v1/fit-overrides/"+job, nil); status != http.StatusNoContent {
		t.Fatalf("DELETE: %d", status)
	}
	status, saved := testutil.Do(t, handler, http.MethodPut, "/api/v1/applications/"+job,
		map[string]any{"status": "saved", "score": 70, "score_version": 4, "fit": 4.2})
	if status != http.StatusOK || saved["fit"] != 4.2 {
		t.Fatalf("PUT application with a fit: %d %v", status, saved)
	}
	if status, _ := testutil.Do(t, handler, http.MethodPut, "/api/v1/skips/"+job, map[string]any{"score": 70, "score_version": 4, "fit": 4.2}); status != http.StatusNoContent {
		t.Fatalf("PUT skip with a fit: %d", status)
	}
}

// Rolling back 00105 drops fit_overrides and the fit of applications and skips.
func TestFitOverridesMigrationRollsBack(t *testing.T) {
	schema := testutil.NewSchema(t)
	ctx := context.Background()
	migrator, err := migrations.Open(schema.URL, migrations.Embedded())
	if err != nil {
		t.Fatal(err)
	}
	defer migrator.Close()
	if _, err := migrator.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, schema.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	fitColumns := func() int {
		t.Helper()
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM information_schema.columns WHERE table_schema = $1 "+
			"AND table_name IN ('applications', 'skips') AND column_name = 'fit'", schema.Name).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	if !schema.HasTable(t, "fit_overrides") || fitColumns() != 2 {
		t.Fatal("up adds fit_overrides and the fit columns")
	}
	if _, err := migrator.DownTo(ctx, 104); err != nil {
		t.Fatal(err)
	}
	if schema.HasTable(t, "fit_overrides") || fitColumns() != 0 {
		t.Fatal("down drops fit_overrides and the fit columns")
	}
	if _, err := migrator.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
}
