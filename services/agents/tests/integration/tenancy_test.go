package integration_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"agents/internal/data/repositories"
	"agents/internal/db"
	"agents/internal/identity"
	"agents/internal/models"
	"agents/internal/tenancy"
	"agents/tests/testutil"
)

// rlsPool connects to the migrated schema as a role RLS applies to: NOSUPERUSER NOBYPASSRLS and owning no table.
func rlsPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	schema := testutil.NewSchema(t)
	scoped := isolatedSchemaAt(t, schema.URL)
	ctx := context.Background()
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		t.Fatal(err)
	}
	role, password := "forge_rls_"+hex.EncodeToString(buf), hex.EncodeToString(buf)
	ident := pgx.Identifier{role}.Sanitize()
	for _, statement := range []string{
		"CREATE ROLE " + ident + " LOGIN PASSWORD '" + password + "' NOSUPERUSER NOBYPASSRLS",
		"GRANT USAGE ON SCHEMA " + pgx.Identifier{schema.Name}.Sanitize() + " TO " + ident,
		"GRANT SELECT, INSERT ON " + pgx.Identifier{schema.Name, "runs"}.Sanitize() + " TO " + ident,
	} {
		if _, err := schema.Admin.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = schema.Admin.Exec(context.Background(), "DROP OWNED BY "+ident)
		_, _ = schema.Admin.Exec(context.Background(), "DROP ROLE "+ident)
	})
	parsed, err := url.Parse(scoped)
	if err != nil {
		t.Fatal(err)
	}
	parsed.User = url.UserPassword(role, password)
	pool, err := db.NewPool(ctx, parsed.String(), 2, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestServiceRunsWithoutTenantAreRecordedForTheNilTenantOnly(t *testing.T) {
	pool := rlsPool(t)
	ctx := context.Background()
	repo := repositories.NewPgRunRepository(pool).WithScope(tenancy.Scope(pool, tenancy.NewResolver(tenancy.DefaultSettings(), tenancy.VerifiedClaims)))
	service := identity.New(uuid.Nil, "svc-cv")
	if err := repo.Record(ctx, service, models.Run{Caller: "svc-cv", Task: "catalog", Model: "m", Outcome: models.OutcomeOK}); err != nil {
		t.Fatalf("a service run without a tenant is recorded: %v", err)
	}
	if runs, err := repo.Recent(ctx, service, 10); err != nil || len(runs) != 1 || runs[0].Task != "catalog" {
		t.Fatalf("the nil tenant sees its run: %+v %v", runs, err)
	}
	tenant := identity.New(uuid.New(), "svc-cv")
	if runs, err := repo.Recent(ctx, tenant, 10); err != nil || len(runs) != 0 {
		t.Fatalf("a tenant does not see the nil tenant's run: %+v %v", runs, err)
	}
	var visible int
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.current_tenant', $1, true)", tenant.TenantID.String()); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT count(*) FROM runs").Scan(&visible)
	})
	if err != nil || visible != 0 {
		t.Fatalf("RLS hides the nil tenant's run from a tenant binding: %d %v", visible, err)
	}
	if err := repo.Record(ctx, tenant, models.Run{Caller: "svc-cv", Task: "write", Model: "m", Outcome: models.OutcomeOK}); err != nil {
		t.Fatalf("a tenant run is recorded: %v", err)
	}
	if runs, err := repo.Recent(ctx, tenant, 10); err != nil || len(runs) != 1 || runs[0].Task != "write" {
		t.Fatalf("the tenant sees only its run: %+v %v", runs, err)
	}
}
