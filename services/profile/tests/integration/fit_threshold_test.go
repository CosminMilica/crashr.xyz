package integration_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"profile/internal/data/repositories"
	"profile/internal/identity"
	"profile/internal/models"
	"profile/migrations"
	"profile/tests/testutil"
)

func TestFitThresholdAgainstPostgres(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgProfileRepository(pool).WithScope(bindTenant(pool))
	owner := identity.New(uuid.New(), uuid.NewString())

	if created, err := repo.Ensure(ctx, owner); err != nil || created.FitThreshold != 4.0 {
		t.Fatalf("a new profile's bar is 4.0: %+v %v", created, err)
	}
	if patched, err := repo.Patch(ctx, owner, models.ProfilePatch{FitThreshold: ptr(3.5)}); err != nil || patched.FitThreshold != 3.5 {
		t.Fatalf("patch the bar: %+v %v", patched, err)
	}
	if kept, err := repo.Patch(ctx, owner, models.ProfilePatch{City: ptr("Cluj")}); err != nil || kept.FitThreshold != 3.5 {
		t.Fatalf("a patch without the bar keeps it: %+v %v", kept, err)
	}
	for _, refused := range []float64{0.5, 5.5} {
		if _, err := repo.Patch(ctx, owner, models.ProfilePatch{FitThreshold: ptr(refused)}); err == nil {
			t.Fatalf("the database refuses a bar of %v", refused)
		}
	}
	if same, err := repo.Ensure(ctx, owner); err != nil || same.FitThreshold != 3.5 {
		t.Fatalf("a refused bar changes nothing: %+v %v", same, err)
	}
}

func TestFitThresholdRoutesUseRealPostgres(t *testing.T) {
	handler, _ := application(t, isolatedSchema(t))
	if status, profile := testutil.Do(t, handler, http.MethodGet, mePath, nil); status != http.StatusOK || profile["fit_threshold"] != float64(4) {
		t.Fatalf("GET: %d %v", status, profile)
	}
	if status, patched := testutil.Do(t, handler, http.MethodPatch, mePath, map[string]any{"fit_threshold": 4.5}); status != http.StatusOK ||
		patched["fit_threshold"] != 4.5 {
		t.Fatalf("PATCH: %d %v", status, patched)
	}
	status, body := testutil.Do(t, handler, http.MethodPatch, mePath, map[string]any{"fit_threshold": 0.5})
	if status != http.StatusUnprocessableEntity || testutil.ErrorCode(body) != "VALIDATION_FAILED" {
		t.Fatalf("PATCH out of range: %d %v", status, body)
	}
	if _, profile := testutil.Do(t, handler, http.MethodGet, mePath, nil); profile["fit_threshold"] != 4.5 {
		t.Fatalf("a refused PATCH keeps the bar: %v", profile)
	}
}

func TestFitThresholdMigrationRollsBack(t *testing.T) {
	ctx := context.Background()
	schema := testutil.NewSchema(t)
	migrator := openMigrator(t, schema.URL, migrations.Embedded())
	if _, err := migrator.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, schema.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	hasColumn := func() bool {
		t.Helper()
		var found bool
		if err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = $1 "+
			"AND table_name = 'profiles' AND column_name = 'fit_threshold')", schema.Name).Scan(&found); err != nil {
			t.Fatal(err)
		}
		return found
	}
	if !hasColumn() {
		t.Fatal("up adds fit_threshold")
	}
	if _, err := migrator.DownTo(ctx, 106); err != nil {
		t.Fatal(err)
	}
	if hasColumn() {
		t.Fatal("down drops fit_threshold")
	}
	if _, err := migrator.Up(ctx); err != nil || !hasColumn() {
		t.Fatalf("up again: %v", err)
	}
}
