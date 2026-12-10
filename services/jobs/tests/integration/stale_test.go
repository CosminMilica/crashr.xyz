package integration_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"jobs/internal/data/repositories"
	"jobs/internal/identity"
	"jobs/internal/models"
)

// An imported job no list showed for two weeks closes, but on a dated platform, which closes by deadline; a job shown
// again reopens. The runtime role, which row-level security applies to, does it without a tenant.
func TestJobsNoListShowedCloseAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	pool := asAppRole(t, migrated(t))
	importer := repositories.NewPgJobRepository(pool)
	reader := repositories.NewPgJobRepository(pool).WithScope(bindTenant(pool))
	me := identity.New(uuid.New(), "me")
	now := time.Now()
	gone, listed, dated := importedJob("1", "DevOps Engineer"), importedJob("2", "SRE"), importedJob("3", "Contabil")
	dated.Origin, dated.Board = "posturi-gov", "iasi"
	for job, seen := range map[*models.ImportedJob]time.Time{&gone: now.Add(-20 * 24 * time.Hour), &listed: now, &dated: now.Add(-20 * 24 * time.Hour)} {
		if _, err := importer.Import(ctx, *job, seen); err != nil {
			t.Fatal(err)
		}
	}
	if closed, err := importer.CloseStale(ctx, now.Add(-14*24*time.Hour), []string{"posturi-gov"}); err != nil || closed != 1 {
		t.Fatalf("only the job no list showed for two weeks closes: %d %v", closed, err)
	}
	open := func() []string {
		t.Helper()
		titles := []string{}
		jobs, err := reader.List(ctx, me, models.JobFilter{Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		for _, job := range jobs {
			titles = append(titles, job.Title)
		}
		return titles
	}
	if titles := open(); len(titles) != 2 || contains(titles, "DevOps Engineer") {
		t.Fatalf("the stale job is out of Find jobs: %v", titles)
	}
	if _, err := importer.Import(ctx, gone, now); err != nil {
		t.Fatal(err)
	}
	if titles := open(); len(titles) != 3 {
		t.Fatalf("a job shown again reopens: %v", titles)
	}
}

// The links of jobs people added are listed and recorded through jobs_unchecked and jobs_checked, the only way the
// importer, without a tenant, reaches them; a gone link closes its job for the person who added it.
func TestLinksOfAddedJobsAreCheckedAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	schema := migrated(t)
	pool := asAppRole(t, schema)
	importer := repositories.NewPgJobRepository(pool)
	people := repositories.NewPgJobRepository(pool).WithScope(bindTenant(pool))
	ana, bob := identity.New(uuid.New(), "ana"), identity.New(uuid.New(), "bob")
	add := func(who identity.IdentityContext, source, url string) uuid.UUID {
		t.Helper()
		job, err := people.Create(ctx, who, models.JobInput{Title: "Platform Engineer", Company: "Northwind", Country: "Romania",
			URL: url, Source: source, ReadFrom: "page_text"}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return job.ID
	}
	anas, bobs := add(ana, "link", "https://northwind.example/jobs/1"), add(bob, "link", "https://contoso.example/jobs/2")
	add(ana, "text", "")
	if _, err := schema.Admin.Exec(ctx, "UPDATE "+schema.Name+".jobs SET created_at = now() - interval '10 days'"); err != nil {
		t.Fatal(err)
	}
	if _, err := importer.Import(ctx, importedJob("9", "SRE"), time.Now()); err != nil {
		t.Fatal(err)
	}

	week := time.Now().Add(-7 * 24 * time.Hour)
	links, err := importer.Unchecked(ctx, week, 10)
	if err != nil || len(links) != 2 || !containsLink(links, anas, "https://northwind.example/jobs/1") || !containsLink(links, bobs, "https://contoso.example/jobs/2") {
		t.Fatalf("every person's added links are due, not pasted text or the catalog: %+v %v", links, err)
	}
	if one, err := importer.Unchecked(ctx, week, 1); err != nil || len(one) != 1 {
		t.Fatalf("at most most: %+v %v", one, err)
	}
	if err := importer.Checked(ctx, anas, true); err != nil {
		t.Fatal(err)
	}
	if err := importer.Checked(ctx, bobs, false); err != nil {
		t.Fatal(err)
	}
	if hers, err := people.Get(ctx, ana, anas); err != nil || hers == nil || hers.ClosedAt == nil {
		t.Fatalf("a gone link closes the job for ana: %+v %v", hers, err)
	}
	if his, err := people.Get(ctx, bob, bobs); err != nil || his == nil || his.ClosedAt != nil {
		t.Fatalf("a live link keeps bob's job open: %+v %v", his, err)
	}
	if again, err := importer.Unchecked(ctx, week, 10); err != nil || len(again) != 0 {
		t.Fatalf("a checked link waits a week: %+v %v", again, err)
	}
	if later, err := importer.Unchecked(ctx, time.Now().Add(time.Minute), 10); err != nil || len(later) != 1 || later[0].ID != bobs {
		t.Fatalf("a closed job is not checked again: %+v %v", later, err)
	}
}

func contains(items []string, item string) bool {
	for _, each := range items {
		if each == item {
			return true
		}
	}
	return false
}

func containsLink(links []repositories.Link, id uuid.UUID, url string) bool {
	for _, link := range links {
		if link.ID == id && link.URL == url {
			return true
		}
	}
	return false
}

// The importer reads its open jobs' titles and labels them again without a tenant: a new field of work is kept, a job
// in none closes, and a closed job or one a person added is never touched.
func TestImportedJobsAreLabelledAgainAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	pool := asAppRole(t, migrated(t))
	importer := repositories.NewPgJobRepository(pool)
	mine := repositories.NewPgJobRepository(pool).WithScope(bindTenant(pool))
	me := identity.New(uuid.New(), "me")
	now := time.Now()
	moved, medical, ended := importedJob("1", "Programator"), importedJob("2", "Specialitatea boli infecțioase la Cabinet BI"), importedJob("3", "SRE")
	moved.Domains, medical.Domains, ended.Domains = []string{"it"}, []string{"it"}, []string{"it"}
	for _, job := range []models.ImportedJob{moved, medical, ended} {
		if _, err := importer.Import(ctx, job, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := importer.CloseJobs(ctx, "greenhouse", "northwind", []string{"3"}); err != nil {
		t.Fatal(err)
	}
	if _, err := mine.Create(ctx, me, models.JobInput{Title: "Cabinet BI", Source: "text"}, []string{"Data"}, []string{"it"}); err != nil {
		t.Fatal(err)
	}
	open, err := importer.OpenImported(ctx)
	if err != nil || len(open) != 2 {
		t.Fatalf("only the open imported jobs: %+v %v", open, err)
	}
	byTitle := map[string]repositories.ImportedTitle{}
	for _, job := range open {
		byTitle[job.Title] = job
	}
	if got := byTitle["Programator"]; got.Origin != "greenhouse" || !slices.Equal(got.Domains, []string{"it"}) || !slices.Equal(got.Areas, []string{"DevOps"}) {
		t.Fatalf("a job's title and field: %+v", got)
	}
	closed, err := importer.Relabel(ctx, []repositories.Relabel{
		{ID: byTitle["Programator"].ID, Domains: []string{"it"}, Areas: []string{"Backend"}},
		{ID: byTitle["Specialitatea boli infecțioase la Cabinet BI"].ID},
	})
	if err != nil || closed != 1 {
		t.Fatalf("one job closes: %d %v", closed, err)
	}
	open, err = importer.OpenImported(ctx)
	if err != nil || len(open) != 1 || open[0].Title != "Programator" || !slices.Equal(open[0].Areas, []string{"Backend"}) {
		t.Fatalf("the moved job takes its new area: %+v %v", open, err)
	}
	jobs, err := mine.List(ctx, me, models.JobFilter{Limit: 10})
	if err != nil || !slices.ContainsFunc(jobs, func(j models.JobCard) bool { return j.Title == "Cabinet BI" && j.ClosedAt == nil }) {
		t.Fatalf("a job a person added stays: %+v %v", jobs, err)
	}
}
