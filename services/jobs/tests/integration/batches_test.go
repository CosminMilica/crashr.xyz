package integration_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"jobs/internal/app"
	"jobs/internal/config"
	"jobs/internal/data/repositories"
	"jobs/internal/identity"
	"jobs/internal/models"
	"jobs/migrations"
	"jobs/tests/testutil"
)

func TestBatchRepositoryAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	pool := asAppRole(t, migrated(t))
	batches := repositories.NewPgBatchRepository(pool).WithScope(bindTenant(pool))
	jobs := repositories.NewPgJobRepository(pool).WithScope(bindTenant(pool))
	ana := identity.New(uuid.New(), "ana")

	if batch, err := batches.Latest(ctx, ana); err != nil || batch != nil {
		t.Fatalf("no batch yet: %+v %v", batch, err)
	}
	urls := []string{"https://jobs.example.com/a", "https://jobs.example.com/b", "https://jobs.example.com/c"}
	started, err := batches.Start(ctx, ana, urls)
	if err != nil || started.Status != models.BatchRunning || started.Counts.Queued != 3 || started.CreatedAt.IsZero() {
		t.Fatalf("started: %+v %v", started, err)
	}
	if _, err := batches.Start(ctx, ana, urls); !errors.Is(err, repositories.ErrBatchRunning) {
		t.Fatalf("one batch at a time: %v", err)
	}
	first, err := batches.Next(ctx, ana, started.ID)
	if err != nil || first.Position != 0 || first.URL != urls[0] || first.Status != models.LinkReading {
		t.Fatalf("first link: %+v %v", first, err)
	}
	second, _ := batches.Next(ctx, ana, started.ID)
	if reading, err := batches.Reading(ctx, ana, started.ID, 1); err != nil || !reading || second.Position != 1 {
		t.Fatalf("second link reading: %v %v", reading, err)
	}
	job, err := jobs.Create(ctx, ana, models.JobInput{Title: "Platform Engineer", URL: "https://jobs.example.com/a/#apply", Source: "link", ReadFrom: "page_text"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if known, err := batches.KnownJob(ctx, ana, "https://jobs.example.com/a"); err != nil || known == nil || *known != job.ID {
		t.Fatalf("the job with the link: %v %v", known, err)
	}
	if known, err := batches.KnownJob(ctx, identity.New(uuid.New(), "bob"), "https://jobs.example.com/a"); err != nil || known != nil {
		t.Fatalf("another person's job is not known: %v %v", known, err)
	}
	reason := "login_required"
	if err := batches.Finish(ctx, ana, started.ID, models.BatchLink{Position: 0, Status: models.LinkAdded, JobID: &job.ID}); err != nil {
		t.Fatal(err)
	}
	if err := batches.Finish(ctx, ana, started.ID, models.BatchLink{Position: 1, Status: models.LinkFailed, Reason: &reason}); err != nil {
		t.Fatal(err)
	}
	midway, _ := batches.Latest(ctx, ana)
	if midway.Status != models.BatchRunning || midway.FinishedAt != nil || midway.Counts.Added != 1 || midway.Counts.Failed != 1 ||
		*midway.Links[0].JobID != job.ID || *midway.Links[1].Reason != reason || midway.Links[2].Status != models.LinkQueued {
		t.Fatalf("midway: %+v", midway)
	}
	third, _ := batches.Next(ctx, ana, started.ID)
	if none, err := batches.Next(ctx, ana, started.ID); err != nil || none != nil {
		t.Fatalf("nothing left queued: %+v %v", none, err)
	}
	if err := batches.Finish(ctx, ana, started.ID, models.BatchLink{Position: third.Position, Status: models.LinkExists, JobID: &job.ID}); err != nil {
		t.Fatal(err)
	}
	done, _ := batches.Latest(ctx, ana)
	if done.Status != models.BatchDone || done.FinishedAt == nil || done.Counts.Exists != 1 {
		t.Fatalf("done: %+v", done)
	}
	replaced, err := batches.Start(ctx, ana, urls[:1])
	if err != nil || replaced.ID == started.ID {
		t.Fatalf("a finished batch is replaced: %+v %v", replaced, err)
	}
	if latest, _ := batches.Latest(ctx, ana); latest.ID != replaced.ID || len(latest.Links) != 1 {
		t.Fatalf("the latest batch: %+v", latest)
	}
	if err := batches.Clear(ctx, ana); err != nil {
		t.Fatal(err)
	}
	if err := batches.Finish(ctx, ana, replaced.ID, models.BatchLink{Position: 0, Status: models.LinkAdded, JobID: &job.ID}); err != nil {
		t.Fatalf("finishing a link of a cleared batch: %v", err)
	}
	if reading, err := batches.Reading(ctx, ana, replaced.ID, 0); err != nil || reading {
		t.Fatalf("a cleared batch reads nothing: %v %v", reading, err)
	}
	if batch, err := batches.Latest(ctx, ana); err != nil || batch != nil {
		t.Fatalf("cleared: %+v %v", batch, err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := batches.Start(cancelled, ana, urls); err == nil {
		t.Fatal("a cancelled start fails")
	}
	if _, err := batches.Recover(cancelled); err == nil {
		t.Fatal("a cancelled recovery fails")
	}
}

// Each person's batches are theirs alone; the recovery, which runs without a tenant, sees every one.
func TestRLSKeepsEachTenantsBatches(t *testing.T) {
	ctx := context.Background()
	pool := asAppRole(t, migrated(t))
	batches := repositories.NewPgBatchRepository(pool).WithScope(bindTenant(pool))
	ana, bob := identity.New(uuid.New(), "ana"), identity.New(uuid.New(), "bob")

	hers, err := batches.Start(ctx, ana, []string{"https://jobs.example.com/a", "https://jobs.example.com/b"})
	if err != nil {
		t.Fatal(err)
	}
	if batch, err := batches.Latest(ctx, bob); err != nil || batch != nil {
		t.Fatalf("bob sees no batch of ana's: %+v %v", batch, err)
	}
	if link, err := batches.Next(ctx, bob, hers.ID); err != nil || link != nil {
		t.Fatalf("bob takes no link of ana's: %+v %v", link, err)
	}
	for _, table := range []string{"link_batches", "batch_links"} {
		var seen int
		if err := pgxCount(ctx, pool, bob.TenantID, "SELECT count(*) FROM "+table, &seen); err != nil || seen != 0 {
			t.Errorf("bob reads %d rows of %s: %v", seen, table, err)
		}
		if err := pgxCount(ctx, pool, uuid.Nil, "SELECT count(*) FROM "+table, &seen); err != nil || seen != 0 {
			t.Errorf("no tenant reads %d rows of %s: %v", seen, table, err)
		}
	}
	if !refused(t, pool, bob.TenantID, "INSERT INTO link_batches (customer_id, subject, id) VALUES ($1, 'bob', $2)", ana.TenantID, uuid.New()) {
		t.Error("the database refuses a batch for another tenant")
	}
	if !refused(t, pool, bob.TenantID, "INSERT INTO batch_links (customer_id, batch_id, position, url) VALUES ($1, $2, 9, 'u')", ana.TenantID, hers.ID) {
		t.Error("the database refuses a link for another tenant")
	}
	if err := batches.Clear(ctx, bob); err != nil {
		t.Fatal(err)
	}
	if batch, _ := batches.Latest(ctx, ana); batch == nil || batch.ID != hers.ID {
		t.Fatal("bob clears only his own batch")
	}

	reading, err := batches.Next(ctx, ana, hers.ID)
	if err != nil || reading == nil {
		t.Fatal(err)
	}
	finished, _ := batches.Start(ctx, bob, []string{"https://jobs.example.com/c"})
	link, _ := batches.Next(ctx, bob, finished.ID)
	if err := batches.Finish(ctx, bob, finished.ID, models.BatchLink{Position: link.Position, Status: models.LinkExists, JobID: &finished.ID}); err != nil {
		t.Fatal(err)
	}
	unfinished, err := repositories.NewPgBatchRepository(pool).Recover(ctx)
	if err != nil || len(unfinished) != 1 || unfinished[0].ID != hers.ID || unfinished[0].Owner.TenantID != ana.TenantID ||
		unfinished[0].Owner.Subject != "ana" {
		t.Fatalf("the unfinished batches: %+v %v", unfinished, err)
	}
	back, _ := batches.Latest(ctx, ana)
	if back.Counts.Queued != 2 || back.Counts.Reading != 0 {
		t.Fatalf("the link left reading is queued again: %+v", back.Counts)
	}
}

// pgxCount scans query's count in a transaction bound to tenant; uuid.Nil binds none.
func pgxCount(ctx context.Context, pool *pgxpool.Pool, tenant uuid.UUID, query string, into *int) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if tenant != uuid.Nil {
			if _, err := tx.Exec(ctx, "SELECT set_config('app.current_tenant', $1, true)", tenant.String()); err != nil {
				return err
			}
		}
		return tx.QueryRow(ctx, query).Scan(into)
	})
}

func TestBatchMigrationRollsBack(t *testing.T) {
	schema := testutil.NewSchema(t)
	m := openMigrator(t, schema.URL, migrations.Embedded())
	ctx := context.Background()
	if _, err := m.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := m.DownTo(ctx, 117); err != nil {
		t.Fatal(err)
	}
	if schema.HasTable(t, "link_batches") || schema.HasTable(t, "batch_links") {
		t.Fatal("rolled back to 117")
	}
	if _, err := m.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if !schema.HasTable(t, "link_batches") || !schema.HasTable(t, "batch_links") {
		t.Fatal("up again")
	}
}

func TestBatchesThroughTheApplication(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	cfg := config.Defaults()
	t.Setenv("JOBS_IMPORT", "")
	service, err := app.Build(&cfg, pool)
	if err != nil || service.Batches == nil {
		t.Fatalf("built: %+v %v", service, err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	if err := service.Batches.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	dev := identity.Dev()
	if _, err := repositories.NewPgJobRepository(pool).Create(context.Background(), dev, models.JobInput{Title: "Known",
		URL: "https://jobs.example.com/known", Source: "link", ReadFrom: "page_text"}, nil, nil); err != nil {
		t.Fatal(err)
	}
	status, started := testutil.Do(t, service.Handler, http.MethodPost, jobsPath+"/batch",
		map[string]any{"urls": []string{"https://jobs.example.com/known/", "http://127.0.0.1:1/job"}})
	if status != http.StatusAccepted {
		t.Fatalf("started: %d %v", status, started)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, batch := testutil.Do(t, service.Handler, http.MethodGet, jobsPath+"/batch", nil)
		if batch["status"] == "done" {
			links := batch["links"].([]any)
			if links[0].(map[string]any)["status"] != "exists" || links[1].(map[string]any)["reason"] != "blocked_address" {
				t.Fatalf("done: %v", batch)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the batch never finished: %v", batch)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if status, _ := testutil.Do(t, service.Handler, http.MethodDelete, jobsPath+"/batch", nil); status != http.StatusNoContent {
		t.Fatalf("cleared: %d", status)
	}
	stop()
	service.Batches.Wait()
}
