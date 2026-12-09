package integration_test

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"applications/internal/data/repositories"
	"applications/internal/identity"
	"applications/internal/models"
	"applications/migrations"
	"applications/tests/testutil"
)

// A person is a tenant: their applications and skips are theirs alone, kept apart by row-level security as well as
// by the queries.
func TestRLSKeepsEachTenantsApplications(t *testing.T) {
	ctx := context.Background()
	pool := asAppRole(t, migrated(t))
	repo := repositories.NewPgApplicationRepository(pool).WithScope(bindTenant(pool))
	ana, bob := identity.New(uuid.New(), "ana"), identity.New(uuid.New(), "bob")
	job, skipped := uuid.New(), uuid.New()

	put(t, repo, ana, job, "saved")
	if err := repo.Skip(ctx, ana, skipped, models.Score{}); err != nil {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, bob); err != nil || len(list) != 0 {
		t.Fatalf("bob sees none of ana's applications: %v %v", list, err)
	}
	if skips, err := repo.Skips(ctx, bob); err != nil || len(skips) != 0 {
		t.Fatalf("bob sees none of ana's skips: %v %v", skips, err)
	}
	put(t, repo, bob, job, "applied")
	if removed, err := repo.Delete(ctx, bob, job); err != nil || !removed {
		t.Fatalf("bob removes his own: %v %v", removed, err)
	}
	if err := repo.ClearSkips(ctx, bob); err != nil {
		t.Fatal(err)
	}
	onAnotherDevice := identity.New(ana.TenantID, "ana-phone")
	if list, err := repo.List(ctx, onAnotherDevice); err != nil || len(list) != 1 || list[0].Status != "saved" {
		t.Fatalf("ana's applications belong to her tenant, whoever signs in to it: %v %v", list, err)
	}
	if skips, err := repo.Skips(ctx, ana); err != nil || len(skips) != 1 {
		t.Fatalf("ana keeps her skip: %v %v", skips, err)
	}
	if !refused(t, pool, bob.TenantID, "INSERT INTO applications (customer_id, subject, job_id, status) VALUES ($1, 'bob', $2, 'saved')",
		ana.TenantID, uuid.New()) {
		t.Fatal("the database refuses a row for another tenant")
	}
	var seen int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM applications").Scan(&seen); err != nil || seen != 0 {
		t.Fatalf("without a tenant no row is visible: %d %v", seen, err)
	}
}

// Interviews and notes follow their application: another tenant can neither read, change nor delete them.
func TestRLSKeepsEachTenantsInterviews(t *testing.T) {
	ctx := context.Background()
	pool := asAppRole(t, migrated(t))
	repo := repositories.NewPgApplicationRepository(pool).WithScope(bindTenant(pool))
	ana, bob := identity.New(uuid.New(), "ana"), identity.New(uuid.New(), "bob")
	job := uuid.New()
	fields := models.InterviewFields{Round: "hr", Format: "video", StartsAt: time.Now().Add(time.Hour), Minutes: 30}

	put(t, repo, ana, job, "applied")
	interview, err := repo.AddInterview(ctx, ana, job, fields)
	if err != nil || interview == nil {
		t.Fatalf("ana adds an interview: %+v %v", interview, err)
	}
	if list, err := repo.List(ctx, bob); err != nil || len(list) != 0 {
		t.Fatalf("bob sees none of ana's applications: %v %v", list, err)
	}
	if added, err := repo.AddInterview(ctx, bob, job, fields); err != nil || added != nil {
		t.Fatalf("bob cannot add to ana's application: %+v %v", added, err)
	}
	if updated, err := repo.UpdateInterview(ctx, bob, job, interview.ID, fields); err != nil || updated != nil {
		t.Fatalf("bob cannot update ana's interview: %+v %v", updated, err)
	}
	if removed, err := repo.DeleteInterview(ctx, bob, job, interview.ID); err != nil || removed {
		t.Fatalf("bob cannot delete ana's interview: %v %v", removed, err)
	}
	if noted, err := repo.SetNote(ctx, bob, job, nil); err != nil || noted != nil {
		t.Fatalf("bob cannot note ana's application: %+v %v", noted, err)
	}
	put(t, repo, bob, job, "applied")
	if theirs, err := repo.AddInterview(ctx, bob, job, fields); err != nil || theirs == nil {
		t.Fatalf("bob adds to his own application for the same job: %+v %v", theirs, err)
	}
	if removed, err := repo.Delete(ctx, bob, job); err != nil || !removed {
		t.Fatalf("bob removes his own: %v %v", removed, err)
	}
	list, err := repo.List(ctx, ana)
	if err != nil || len(list) != 1 || len(list[0].Interviews) != 1 || list[0].Interviews[0].ID != interview.ID ||
		!list[0].Interviews[0].UpdatedAt.Equal(interview.UpdatedAt) || list[0].Status != "interview" {
		t.Fatalf("ana's interview is untouched: %+v %v", list, err)
	}
	if !refused(t, pool, bob.TenantID, "INSERT INTO interviews (customer_id, subject, job_id, round, format, starts_at, minutes) "+
		"VALUES ($1, 'bob', $2, 'hr', 'video', NOW(), 30)", ana.TenantID, job) {
		t.Fatal("the database refuses an interview for another tenant")
	}
	var seen int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM interviews").Scan(&seen); err != nil || seen != 0 {
		t.Fatalf("without a tenant no interview is visible: %d %v", seen, err)
	}
}

// Follow-ups and reminders follow their application: another tenant can neither read, add, change nor delete them.
func TestRLSKeepsEachTenantsFollowUps(t *testing.T) {
	ctx := context.Background()
	pool := asAppRole(t, migrated(t))
	repo := repositories.NewPgApplicationRepository(pool).WithScope(bindTenant(pool))
	ana, bob := identity.New(uuid.New(), "ana"), identity.New(uuid.New(), "bob")
	job := uuid.New()
	fields := models.FollowUpFields{Channel: "email", Note: ref("Short message")}
	day := time.Now().UTC().AddDate(0, 0, 2)

	put(t, repo, ana, job, "applied")
	followUp, err := repo.AddFollowUp(ctx, ana, job, fields)
	if err != nil || followUp == nil {
		t.Fatalf("ana adds a follow-up: %+v %v", followUp, err)
	}
	if _, err := repo.SetRemindOn(ctx, ana, job, &day); err != nil {
		t.Fatal(err)
	}
	if added, err := repo.AddFollowUp(ctx, bob, job, fields); err != nil || added != nil {
		t.Fatalf("bob cannot add to ana's application: %+v %v", added, err)
	}
	if removed, err := repo.DeleteFollowUp(ctx, bob, job, followUp.ID); err != nil || removed {
		t.Fatalf("bob cannot delete ana's follow-up: %v %v", removed, err)
	}
	if reminded, err := repo.SetRemindOn(ctx, bob, job, nil); err != nil || reminded != nil {
		t.Fatalf("bob cannot change ana's reminder: %+v %v", reminded, err)
	}
	put(t, repo, bob, job, "applied")
	if theirs, err := repo.AddFollowUp(ctx, bob, job, fields); err != nil || theirs == nil {
		t.Fatalf("bob adds to his own application for the same job: %+v %v", theirs, err)
	}
	if list, err := repo.List(ctx, bob); err != nil || len(list) != 1 || len(list[0].FollowUps) != 1 || list[0].FollowUps[0].ID == followUp.ID {
		t.Fatalf("bob sees only his own follow-up: %+v %v", list, err)
	}
	if removed, err := repo.Delete(ctx, bob, job); err != nil || !removed {
		t.Fatalf("bob removes his own: %v %v", removed, err)
	}
	list, err := repo.List(ctx, ana)
	if err != nil || len(list) != 1 || len(list[0].FollowUps) != 1 || list[0].FollowUps[0].ID != followUp.ID ||
		list[0].RemindOn == nil || *list[0].RemindOn != day.Format(time.DateOnly) {
		t.Fatalf("ana's follow-up and reminder are untouched: %+v %v", list, err)
	}
	if !refused(t, pool, bob.TenantID, "INSERT INTO follow_ups (customer_id, subject, job_id, sent_at, channel) "+
		"VALUES ($1, 'bob', $2, NOW(), 'email')", ana.TenantID, job) {
		t.Fatal("the database refuses a follow-up for another tenant")
	}
	var touched int64
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.current_tenant', $1, true)", bob.TenantID.String()); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "UPDATE follow_ups SET note = NULL WHERE customer_id = $1", ana.TenantID)
		touched = tag.RowsAffected()
		return err
	})
	if err != nil || touched != 0 {
		t.Fatalf("bob's update reaches none of ana's follow-ups: %d %v", touched, err)
	}
	var seen int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM follow_ups").Scan(&seen); err != nil || seen != 0 {
		t.Fatalf("without a tenant no follow-up is visible: %d %v", seen, err)
	}
}

// Keep anyway overrides are each tenant's own: another tenant can neither read, change nor delete them.
func TestRLSKeepsEachTenantsFitOverrides(t *testing.T) {
	ctx := context.Background()
	pool := asAppRole(t, migrated(t))
	repo := repositories.NewPgApplicationRepository(pool).WithScope(bindTenant(pool))
	ana, bob := identity.New(uuid.New(), "ana"), identity.New(uuid.New(), "bob")
	job := uuid.New()

	if _, err := repo.PutFitOverride(ctx, ana, job, 3.2, 4); err != nil {
		t.Fatal(err)
	}
	if items, err := repo.FitOverrides(ctx, bob); err != nil || len(items) != 0 {
		t.Fatalf("bob sees none of ana's overrides: %v %v", items, err)
	}
	if err := repo.DeleteFitOverride(ctx, bob, job); err != nil {
		t.Fatal(err)
	}
	if theirs, err := repo.PutFitOverride(ctx, bob, job, 1.5, 5); err != nil || theirs.Fit != 1.5 {
		t.Fatalf("bob's PUT keeps his own override for the same job: %+v %v", theirs, err)
	}
	if items, err := repo.FitOverrides(ctx, ana); err != nil || len(items) != 1 || items[0].Fit != 3.2 || items[0].ScoreVersion != 4 {
		t.Fatalf("ana's override is untouched: %+v %v", items, err)
	}
	if !refused(t, pool, bob.TenantID, "INSERT INTO fit_overrides (customer_id, subject, job_id, fit, score_version) VALUES ($1, 'bob', $2, 4.0, 4)",
		ana.TenantID, uuid.New()) {
		t.Fatal("the database refuses an override for another tenant")
	}
	var touched int64
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.current_tenant', $1, true)", bob.TenantID.String()); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "UPDATE fit_overrides SET fit = 5.0 WHERE customer_id = $1", ana.TenantID)
		touched = tag.RowsAffected()
		return err
	})
	if err != nil || touched != 0 {
		t.Fatalf("bob's update reaches none of ana's rows: %d %v", touched, err)
	}
	var seen int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM fit_overrides").Scan(&seen); err != nil || seen != 0 {
		t.Fatalf("without a tenant no override is visible: %d %v", seen, err)
	}
}

// asAppRole connects to the schema as a new role row-level security applies to (NOSUPERUSER NOBYPASSRLS, owning
// nothing), with the grants deploy/compose/db-app-role.sh gives a service's runtime role.
func asAppRole(t *testing.T, schema testutil.TestSchema) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	role, password := "hoply_rls_"+strings.ReplaceAll(uuid.NewString(), "-", "")[:16], uuid.NewString()
	name := pgx.Identifier{role}.Sanitize()
	for _, statement := range []string{
		"CREATE ROLE " + name + " LOGIN PASSWORD '" + password + "' NOSUPERUSER NOBYPASSRLS",
		"GRANT USAGE ON SCHEMA " + schema.Name + " TO " + name,
		"GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA " + schema.Name + " TO " + name,
		"GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA " + schema.Name + " TO " + name,
	} {
		if _, err := schema.Admin.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	parsed, err := url.Parse(schema.URL)
	if err != nil {
		t.Fatal(err)
	}
	parsed.User = url.UserPassword(role, password)
	pool, err := pgxpool.New(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		for _, statement := range []string{"DROP OWNED BY " + name, "DROP ROLE " + name} {
			if _, err := schema.Admin.Exec(context.Background(), statement); err != nil {
				t.Errorf("%s: %v", statement, err)
			}
		}
	})
	return pool
}

// migrated is a new schema with the service's migrations.
func migrated(t *testing.T) testutil.TestSchema {
	t.Helper()
	schema := testutil.NewSchema(t)
	if err := migrations.Up(context.Background(), schema.URL); err != nil {
		t.Fatal(err)
	}
	return schema
}

// refused reports whether writing a row for another tenant than the one bound fails under row-level security.
func refused(t *testing.T, pool *pgxpool.Pool, bound uuid.UUID, statement string, args ...any) bool {
	t.Helper()
	err := pgx.BeginFunc(context.Background(), pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(context.Background(), "SELECT set_config('app.current_tenant', $1, true)", bound.String()); err != nil {
			return err
		}
		_, err := tx.Exec(context.Background(), statement, args...)
		return err
	})
	return err != nil && strings.Contains(err.Error(), "row-level security")
}
