package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"cv/internal/data/repositories"
	"cv/internal/identity"
	"cv/migrations"
	"cv/tests/testutil"
)

// The daily count of a person's analyses is theirs alone, holds what is left of the window and prunes the rest.
func TestRLSKeepsEachTenantsAnalysisRequests(t *testing.T) {
	ctx := context.Background()
	pool := asAppRole(t, migrated(t))
	repo := repositories.NewPgCvRepository(pool).WithScope(bindTenant(pool))
	ana, bob := identity.New(uuid.New(), "ana"), identity.New(uuid.New(), "bob")
	now := time.Now().UTC().Truncate(time.Microsecond)
	window := 24 * time.Hour

	for i, at := range []time.Time{now.Add(-25 * time.Hour), now.Add(-23 * time.Hour), now.Add(-time.Hour)} {
		allowed, _, err := repo.RequestAnalysis(ctx, ana, uuid.New(), at, 2, window)
		if err != nil || !allowed {
			t.Fatalf("request %d: %v %v", i, allowed, err)
		}
	}
	allowed, until, err := repo.RequestAnalysis(ctx, ana, uuid.New(), now, 2, window)
	if err != nil || allowed || !until.Equal(now.Add(-23*time.Hour).Add(window)) {
		t.Fatalf("the third within a day: %v %v %v", allowed, until, err)
	}
	if allowed, _, err := repo.RequestAnalysis(ctx, bob, uuid.New(), now, 2, window); err != nil || !allowed {
		t.Fatalf("bob counts his own: %v %v", allowed, err)
	}
	var seen int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM analysis_requests").Scan(&seen); err != nil || seen != 0 {
		t.Fatalf("without a tenant no request is visible: %d %v", seen, err)
	}
	var kept int
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.current_tenant', $1, true)", ana.TenantID.String()); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT count(*) FROM analysis_requests").Scan(&kept)
	})
	if err != nil || kept != 2 {
		t.Fatalf("ana's requests older than a day are pruned: %d %v", kept, err)
	}
	if !refused(t, pool, bob.TenantID, "INSERT INTO analysis_requests (customer_id, job_id) VALUES ($1, $2)", ana.TenantID, uuid.New()) {
		t.Fatal("the database refuses a request for another tenant")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := repo.RequestAnalysis(cancelled, ana, uuid.New(), now, 2, window); err == nil {
		t.Fatal("a cancelled request fails")
	}
}

func TestTheAnalysisRequestsMigrationRollsBackAndAppliesAgain(t *testing.T) {
	schema := testutil.NewSchema(t)
	p := openMigrator(t, schema.URL, migrations.Embedded())
	ctx := context.Background()
	runMigrate(t, p, "up")
	latest := migrationVersion(t, p)
	if !schema.HasTable(t, "analysis_requests") {
		t.Fatal("up creates analysis_requests")
	}
	if _, err := p.DownTo(ctx, 109); err != nil {
		t.Fatal(err)
	}
	if migrationVersion(t, p) != 109 || schema.HasTable(t, "analysis_requests") {
		t.Fatal("down to 109 removes it")
	}
	runMigrate(t, p, "up")
	if migrationVersion(t, p) != latest || !schema.HasTable(t, "analysis_requests") {
		t.Fatal("up again restores it")
	}
}
