package integration_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"jobs/internal/data/repositories"
	"jobs/internal/identity"
	"jobs/internal/models"
	"jobs/migrations"
	"jobs/tests/testutil"
)

func unreadJob(id string, posted *time.Time, about string) models.ImportedJob {
	job := importedJob(id, "Job "+id)
	job.MustHave, job.NiceToHave, job.Responsibilities, job.Qualifications = nil, nil, nil, nil
	job.About, job.PostedAt, job.AdHash = about, posted, "ad-"+id
	return job
}

// The CV service reads the catalog jobs whose ad the rules read no requirement from: open, with no owner, on the
// rules' requirements with none, an ad of at least models.UnreadAd characters, not tried within a week; newest first.
func TestUnreadCatalogJobsAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	schema := migrated(t)
	pool := asAppRole(t, schema)
	importer := repositories.NewPgJobRepository(pool)
	repo := repositories.NewPgJobRepository(pool).WithScope(bindTenant(pool))
	cv, person := identity.New(uuid.New(), "svc-cv"), identity.New(uuid.New(), "ana")
	day := func(d int) *time.Time {
		at := time.Date(2026, 12, d, 9, 0, 0, 0, time.UTC)
		return &at
	}
	long := strings.Repeat("Run the platform. ", 20)
	newest, older, undated := unreadJob("newest", day(9), long), unreadJob("older", day(2), long), unreadJob("undated", nil, long)
	summed := unreadJob("summed", day(5), strings.Repeat("x", 100))
	summed.Responsibilities, summed.Qualifications = []string{strings.Repeat("r", 100)}, []string{strings.Repeat("q", 100)}
	short := unreadJob("short", day(8), strings.Repeat("x", models.UnreadAd-1))
	required := unreadJob("required", day(8), long)
	required.MustHave = []string{"Kubernetes"}
	nice := unreadJob("nice", day(8), long)
	nice.NiceToHave = []string{"Go"}
	analysed, closed, tried, triedLong := unreadJob("analysed", day(8), long), unreadJob("closed", day(8), long), unreadJob("tried", day(8), long), unreadJob("tried-long", day(1), long)
	for _, job := range []models.ImportedJob{newest, older, undated, summed, short, required, nice, analysed, closed, tried, triedLong} {
		if _, err := importer.Import(ctx, job, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := repo.Create(ctx, person, models.JobInput{Title: "My job", Company: "Contoso", About: long, Source: "text", ReadFrom: "page_text"}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := importer.CloseJobs(ctx, closed.Origin, closed.Board, []string{closed.ExternalID}); err != nil {
		t.Fatal(err)
	}
	idOf := func(external string) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := schema.Admin.QueryRow(ctx, "SELECT id FROM "+schema.Name+".jobs WHERE external_id = $1", external).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	if job, err := repo.SetRequirements(ctx, cv, idOf("analysed"), models.RequirementsInput{}); err != nil || job == nil {
		t.Fatalf("analysed: %v %v", job, err)
	}
	for _, external := range []string{"tried", "tried-long"} {
		if marked, err := repo.ReadTried(ctx, cv, idOf(external)); err != nil || !marked {
			t.Fatalf("tried %s: %v %v", external, marked, err)
		}
	}
	if _, err := schema.Admin.Exec(ctx, "UPDATE "+schema.Name+".jobs SET read_tried_at = now() - interval '8 days' WHERE external_id = 'tried-long'"); err != nil {
		t.Fatal(err)
	}
	titles := func(limit int) []string {
		t.Helper()
		jobs, err := repo.Unread(ctx, cv, limit)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, job := range jobs {
			out = append(out, job.Title)
		}
		return out
	}
	if got := strings.Join(titles(10), ", "); got != "Job newest, Job summed, Job older, Job tried-long, Job undated" {
		t.Fatalf("unread, newest first: %s", got)
	}
	if got := titles(2); len(got) != 2 || got[0] != "Job newest" {
		t.Fatalf("limit: %v", got)
	}

	mine, err := repo.List(ctx, person, models.JobFilter{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	for _, card := range mine {
		if card.AddedByMe {
			if marked, err := repo.ReadTried(ctx, person, card.ID); err != nil || marked {
				t.Fatalf("a person's own job is not a catalog job: %v %v", marked, err)
			}
		}
	}
	if marked, err := repo.ReadTried(ctx, cv, uuid.New()); err != nil || marked {
		t.Fatalf("an unknown job: %v %v", marked, err)
	}

	if marked, err := repo.ReadTried(ctx, cv, idOf("newest")); err != nil || !marked {
		t.Fatalf("newest tried: %v %v", marked, err)
	}
	if got := titles(10); contains(got, "Job newest") {
		t.Fatalf("a job tried now waits a week: %v", got)
	}
	same := newest
	if _, err := importer.Import(ctx, same, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := titles(10); contains(got, "Job newest") {
		t.Fatalf("the same ad keeps its try: %v", got)
	}
	changed := newest
	changed.AdHash = "ad-newest-changed"
	if _, err := importer.Import(ctx, changed, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := titles(10); len(got) == 0 || got[0] != "Job newest" {
		t.Fatalf("a changed ad is read again: %v", got)
	}
}

func TestReadTriedMigrationRollsBack(t *testing.T) {
	schema := testutil.NewSchema(t)
	m := openMigrator(t, schema.URL, migrations.Embedded())
	ctx := context.Background()
	if _, err := m.Up(ctx); err != nil {
		t.Fatal(err)
	}
	column := func() bool {
		t.Helper()
		var found bool
		if err := schema.Admin.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = $1 "+
			"AND table_name = 'jobs' AND column_name = 'read_tried_at')", schema.Name).Scan(&found); err != nil {
			t.Fatal(err)
		}
		return found
	}
	if !column() {
		t.Fatal("read_tried_at after up")
	}
	if _, err := m.DownTo(ctx, 118); err != nil {
		t.Fatal(err)
	}
	if column() {
		t.Fatal("rolled back to 118")
	}
	if _, err := m.Up(ctx); err != nil || !column() {
		t.Fatalf("up again: %v", err)
	}
}
