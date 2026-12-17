package integration_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"agents/internal/app"
	"agents/internal/config"
	"agents/internal/data/repositories"
	"agents/internal/db"
	"agents/internal/identity"
	"agents/internal/models"
	"agents/migrations"
	"agents/tests/testutil"
)

const runsPath = "/api/v1/runs"

// isolatedSchema migrates a fresh schema and returns a url whose connections
// use it, so tests never touch the developer's tables.
func isolatedSchema(t *testing.T) string {
	t.Helper()
	return isolatedSchemaAt(t, testutil.NewSchema(t).URL)
}

func isolatedSchemaAt(t *testing.T, scoped string) string {
	t.Helper()
	ctx := context.Background()
	if err := migrations.Up(ctx, scoped); err != nil {
		t.Fatal(err)
	}
	if err := migrations.Up(ctx, scoped); err != nil {
		t.Fatalf("migrations must be idempotent: %v", err)
	}
	return scoped
}

func application(t *testing.T, databaseURL string) (http.Handler, *pgxpool.Pool) {
	t.Helper()
	pool, err := db.NewPool(context.Background(), databaseURL, 4, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	cfg := config.Defaults()
	return app.New(&cfg, pool), pool
}

// bindTenant runs each call in a transaction bound to the caller's tenant, as
// database.multitenancy=shared_rls does, so the test holds under forced RLS.
func bindTenant(pool *pgxpool.Pool) repositories.Scope {
	return func(ctx context.Context, ident identity.IdentityContext, fn func(repositories.DBTX) error) error {
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "SELECT set_config('app.current_tenant', $1, true)", ident.TenantID.String()); err != nil {
				return err
			}
			return fn(tx)
		})
	}
}

func TestReadinessQueriesRealPostgres(t *testing.T) {
	handler, _ := application(t, testutil.DatabaseURL(t))
	status, body := testutil.Do(t, handler, http.MethodGet, "/api/v1/health/ready", nil)
	if status != http.StatusOK || body["status"] != "UP" {
		t.Fatalf("ready: %d %v", status, body)
	}
}

func TestRunsAreRecordedPerTenant(t *testing.T) {
	handler, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgRunRepository(pool).WithScope(bindTenant(pool))
	owner := identity.New(uuid.New(), "svc-cv")
	other := identity.New(uuid.New(), "svc-cv")
	if err := repo.Record(ctx, owner, models.Run{Caller: "svc-cv", Task: "write", Model: "claude-sonnet-5-5", Outcome: models.OutcomeOK, DurationMS: 1200}); err != nil {
		t.Fatal(err)
	}
	runs, err := repo.Recent(ctx, owner, 10)
	if err != nil || len(runs) != 1 || runs[0].Task != "write" || runs[0].DurationMS != 1200 || runs[0].ID == uuid.Nil {
		t.Fatalf("owner's runs: %+v %v", runs, err)
	}
	if runs[0].Provider != models.ProviderClaude {
		t.Fatalf("a run with no provider is Claude's: %+v", runs[0])
	}
	if runs, err := repo.Recent(ctx, other, 10); err != nil || len(runs) != 0 {
		t.Fatalf("another tenant's runs: %+v %v", runs, err)
	}
	if err := repo.Record(ctx, owner, models.Run{Caller: "svc-cv", Task: "requirements", Provider: models.ProviderLocal, Model: "fast", Outcome: models.OutcomeLocalUnavailable}); err != nil {
		t.Fatalf("a local run that found no model: %v", err)
	}
	if runs, err := repo.Recent(ctx, owner, 10); err != nil || len(runs) != 2 || runs[0].Provider != models.ProviderLocal || runs[0].Outcome != models.OutcomeLocalUnavailable {
		t.Fatalf("the local run, newest first: %+v %v", runs, err)
	}
	if err := repo.Record(ctx, owner, models.Run{Caller: "svc-cv", Task: "write", Model: "m", Outcome: "maybe"}); err == nil {
		t.Fatal("an unknown outcome is refused")
	}
	if err := repo.Record(ctx, owner, models.Run{Caller: "svc-cv", Task: "write", Provider: "gpt", Model: "m", Outcome: models.OutcomeOK}); err == nil {
		t.Fatal("an unknown provider is refused")
	}
	if status, body := testutil.Do(t, handler, http.MethodGet, runsPath, nil); status != http.StatusOK || len(body["items"].([]any)) != 0 {
		t.Fatalf("the dev tenant's runs: %d %v", status, body)
	}
	pool.Close()
	if _, err := repo.Recent(ctx, owner, 10); err == nil {
		t.Fatal("a closed pool fails")
	}
}

func TestMigrationsRejectUnreachableDatabase(t *testing.T) {
	if err := migrations.Up(context.Background(), "postgresql://postgres:postgres@127.0.0.1:1/none?connect_timeout=1"); err == nil {
		t.Fatal("an unreachable database fails")
	}
}
