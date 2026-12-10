package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"cv/internal/app"
	"cv/internal/config"
	"cv/internal/data/repositories"
	"cv/internal/upstream"
	"cv/internal/writer"
	"cv/migrations"
	"cv/tests/testutil"
)

func TestCatalogReadsAreCountedAcrossRestartsAndForgottenAfterAMonth(t *testing.T) {
	ctx := context.Background()
	pool := asAppRole(t, migrated(t))
	store := repositories.NewPgCvRepository(pool)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	old := repositories.CatalogRead{JobID: uuid.New(), At: now.Add(-40 * 24 * time.Hour), Outcome: "read", Kept: 3}
	for _, read := range []repositories.CatalogRead{
		old,
		{JobID: uuid.New(), At: now.Add(-25 * time.Hour), Outcome: "failed"},
		{JobID: uuid.New(), At: now.Add(-time.Hour), Outcome: "read", Kept: 5, Dropped: 2},
	} {
		if err := store.RecordCatalogRead(ctx, read); err != nil {
			t.Fatal(err)
		}
	}
	if count, err := store.CatalogReadsSince(ctx, now.Add(-24*time.Hour)); err != nil || count != 1 {
		t.Fatalf("the last day: %d %v", count, err)
	}
	if count, err := store.CatalogReadsSince(ctx, now.Add(-60*24*time.Hour)); err != nil || count != 2 {
		t.Fatalf("a read older than a month is forgotten: %d %v", count, err)
	}
	if err := store.RecordCatalogRead(ctx, repositories.CatalogRead{JobID: uuid.New(), At: now, Outcome: "skipped"}); err == nil {
		t.Fatal("an unknown outcome is refused")
	}
	pool.Close()
	if _, err := store.CatalogReadsSince(ctx, now); err == nil {
		t.Fatal("a closed pool fails")
	}
	if err := store.RecordCatalogRead(ctx, old); err == nil {
		t.Fatal("a closed pool fails")
	}
}

func TestTheServiceReadsTheCatalogOnlyWithSourcesThatListIt(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	cfg := config.Defaults()
	if app.BuildWith(&cfg, pool, newSeedSources(t), writer.New(nil), nil).Catalog != nil {
		t.Fatal("sources that cannot list catalog jobs leave the reader out")
	}
	if app.BuildWith(&cfg, pool, upstream.New("http://profile", "http://jobs"), writer.New(nil), nil).Catalog == nil {
		t.Fatal("the services' client reads the catalog")
	}
}

func TestTheCatalogReadsMigrationRollsBackTo112AndAppliesAgain(t *testing.T) {
	ctx := context.Background()
	schema := testutil.NewSchema(t)
	p := openMigrator(t, schema.URL, migrations.Embedded())
	runMigrate(t, p, "up")
	latest := migrationVersion(t, p)
	if latest < 113 || !schema.HasTable(t, "catalog_reads") {
		t.Fatal("up creates catalog_reads")
	}
	if _, err := p.DownTo(ctx, 112); err != nil {
		t.Fatal(err)
	}
	if migrationVersion(t, p) != 112 || schema.HasTable(t, "catalog_reads") || !schema.HasTable(t, "practice_sessions") {
		t.Fatal("down to 112 removes catalog_reads only")
	}
	runMigrate(t, p, "up")
	if migrationVersion(t, p) != latest || !schema.HasTable(t, "catalog_reads") {
		t.Fatal("up again restores it")
	}
}
