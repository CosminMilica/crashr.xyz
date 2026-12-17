package integration_test

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"applications/internal/apperrors"
	"applications/internal/data/repositories"
	"applications/internal/identity"
	"applications/internal/models"
	"applications/migrations"
	"applications/tests/testutil"
)

func refusedFor(t *testing.T, err error, reason string) *apperrors.Error {
	t.Helper()
	var refused *apperrors.Error
	if !errors.As(err, &refused) || refused.Code != apperrors.ConstraintViolation || refused.Context["reason"] != reason {
		t.Fatalf("expected 409 %s: %v", reason, err)
	}
	return refused
}

func countFollowUps(t *testing.T, pool *pgxpool.Pool, job uuid.UUID) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT COUNT(*) FROM follow_ups WHERE job_id = $1", job).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestFollowUps(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	repo := repositories.NewPgApplicationRepository(pool).WithScope(bindTenant(pool))
	ctx := context.Background()
	me := identity.New(uuid.New(), uuid.NewString())
	job, other := uuid.New(), uuid.New()
	email := models.FollowUpFields{Channel: "email"}

	if missing, err := repo.AddFollowUp(ctx, me, job, email); err != nil || missing != nil {
		t.Fatalf("no application, no follow-up: %+v %v", missing, err)
	}
	for _, unsent := range []models.StatusChange{{Status: "saved"}, {Status: "cv_ready"}, {Status: "closed", Outcome: ref("withdrew")}} {
		change(t, repo, me, job, unsent)
		_, err := repo.AddFollowUp(ctx, me, job, email)
		refusedFor(t, err, "not_sent")
	}
	applied := put(t, repo, me, job, "applied")
	if applied.RemindOn != nil || applied.FollowUps == nil || len(applied.FollowUps) != 0 {
		t.Fatalf("an application starts without a reminder or follow-ups: %+v", applied)
	}
	reminded, err := repo.SetRemindOn(ctx, me, job, ref(time.Now().UTC().AddDate(0, 0, 3)))
	if err != nil || reminded.RemindOn == nil {
		t.Fatalf("remind: %+v %v", reminded, err)
	}

	monday := time.Date(2026, 12, 7, 9, 30, 0, 0, time.FixedZone("EET", 2*60*60))
	later, err := repo.AddFollowUp(ctx, me, job, models.FollowUpFields{Channel: "linkedin", SentAt: &monday, Note: ref("Asked about next steps")})
	if err != nil || later.ID == uuid.Nil || later.JobID != job || later.Channel != "linkedin" || !later.SentAt.Equal(monday) ||
		*later.Note != "Asked about next steps" || later.CreatedAt.IsZero() {
		t.Fatalf("add: %+v %v", later, err)
	}
	earlier, err := repo.AddFollowUp(ctx, me, job, models.FollowUpFields{Channel: "phone", SentAt: ref(monday.Add(-48 * time.Hour))})
	if err != nil || earlier.Note != nil {
		t.Fatalf("add without a note: %+v %v", earlier, err)
	}
	now, err := repo.AddFollowUp(ctx, me, job, email)
	if err != nil || !now.SentAt.Equal(now.CreatedAt) {
		t.Fatalf("sent_at defaults to now: %+v %v", now, err)
	}
	list, err := repo.List(ctx, me)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %+v %v", list, err)
	}
	followed := list[0]
	if followed.Status != "applied" || followed.RemindOn != nil || !followed.UpdatedAt.After(reminded.UpdatedAt) ||
		!sameTime(followed.AppliedAt, applied.AppliedAt) || len(followed.FollowUps) != 3 ||
		followed.FollowUps[0].ID != earlier.ID || followed.FollowUps[1].ID != later.ID || followed.FollowUps[2].ID != now.ID {
		t.Fatalf("a follow-up keeps the status, clears the reminder and moves updated_at; sorted by sent_at: %+v", followed)
	}
	if withFollowUps := put(t, repo, me, job, "contacted"); len(withFollowUps.FollowUps) != 3 {
		t.Fatalf("PUT returns the follow-ups: %+v", withFollowUps)
	}
	if noted, err := repo.SetNote(ctx, me, job, ref("x")); err != nil || len(noted.FollowUps) != 3 {
		t.Fatalf("the note returns the follow-ups: %+v %v", noted, err)
	}

	same := monday.Add(-24 * time.Hour)
	first, _ := repo.AddFollowUp(ctx, me, job, models.FollowUpFields{Channel: "other", SentAt: &same})
	second, _ := repo.AddFollowUp(ctx, me, job, models.FollowUpFields{Channel: "other", SentAt: &same})
	sorted, _ := repo.List(ctx, me)
	low, high := first.ID, second.ID
	if high.String() < low.String() {
		low, high = high, low
	}
	if ids := sorted[0].FollowUps; ids[1].ID != low || ids[2].ID != high {
		t.Fatalf("the same sent_at sorts by id: %+v", ids)
	}

	put(t, repo, me, other, "applied")
	for name, target := range map[string]uuid.UUID{"an unknown id": job, "an id of another application": other} {
		id := later.ID
		if name == "an unknown id" {
			id = uuid.New()
		}
		if removed, err := repo.DeleteFollowUp(ctx, me, target, id); err != nil || removed {
			t.Fatalf("delete %s: %v %v", name, removed, err)
		}
	}
	beforeDelete, _ := repo.List(ctx, me)
	if removed, err := repo.DeleteFollowUp(ctx, me, job, later.ID); err != nil || !removed {
		t.Fatalf("delete: %v %v", removed, err)
	}
	afterDelete, _ := repo.List(ctx, me)
	if len(afterDelete[1].FollowUps) != 4 || !afterDelete[1].UpdatedAt.Equal(beforeDelete[1].UpdatedAt) || afterDelete[1].JobID != job {
		t.Fatalf("deleting a follow-up keeps updated_at: %+v", afterDelete)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO follow_ups (customer_id, subject, job_id, sent_at, channel) VALUES ($1, 'me', $2, NOW(), 'fax')",
		me.TenantID, job); err == nil {
		t.Fatal("the database refuses an unknown channel")
	}

	for range repositories.MaxFollowUps - 4 {
		if _, err := repo.AddFollowUp(ctx, me, job, email); err != nil {
			t.Fatal(err)
		}
	}
	_, err = repo.AddFollowUp(ctx, me, job, email)
	if refused := refusedFor(t, err, "too_many_entries"); refused.Context["limit"] != repositories.MaxFollowUps {
		t.Fatalf("the limit: %v", refused.Context)
	}

	if removed, err := repo.Delete(ctx, me, job); err != nil || !removed {
		t.Fatalf("delete the application: %v %v", removed, err)
	}
	if left := countFollowUps(t, pool, job); left != 0 {
		t.Fatalf("the follow-ups go with the application: %d left", left)
	}
}

func TestRemindOn(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	repo := repositories.NewPgApplicationRepository(pool).WithScope(bindTenant(pool))
	ctx := context.Background()
	me := identity.New(uuid.New(), uuid.NewString())
	job := uuid.New()
	day := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)

	if missing, err := repo.SetRemindOn(ctx, me, job, &day); err != nil || missing != nil {
		t.Fatalf("no application, no reminder: %+v %v", missing, err)
	}
	put(t, repo, me, job, "cv_ready")
	_, err := repo.SetRemindOn(ctx, me, job, &day)
	refusedFor(t, err, "not_sent")
	if cleared, err := repo.SetRemindOn(ctx, me, job, nil); err != nil || cleared.RemindOn != nil {
		t.Fatalf("clearing is always allowed: %+v %v", cleared, err)
	}
	offer := put(t, repo, me, job, "offer")
	set, err := repo.SetRemindOn(ctx, me, job, &day)
	if err != nil || set.RemindOn == nil || *set.RemindOn != "2027-01-15" || set.Status != "offer" || !set.UpdatedAt.After(offer.UpdatedAt) ||
		set.Interviews == nil || set.FollowUps == nil {
		t.Fatalf("remind: %+v %v", set, err)
	}
	if kept := put(t, repo, me, job, "interview"); kept.RemindOn == nil || *kept.RemindOn != "2027-01-15" {
		t.Fatalf("a status other than closed keeps the reminder: %+v", kept)
	}
	if kept := put(t, repo, me, job, "cv_ready"); kept.RemindOn == nil {
		t.Fatalf("a new CV keeps the reminder: %+v", kept)
	}
	closed := change(t, repo, me, job, models.StatusChange{Status: "closed", Outcome: ref("rejected")})
	if closed.RemindOn != nil {
		t.Fatalf("closing clears the reminder: %+v", closed)
	}
	_, err = repo.SetRemindOn(ctx, me, job, &day)
	refusedFor(t, err, "not_sent")
	if cleared, err := repo.SetRemindOn(ctx, me, job, nil); err != nil || cleared.RemindOn != nil || cleared.Status != "closed" {
		t.Fatalf("clearing at closed: %+v %v", cleared, err)
	}
}

func TestStatusesWithoutReminderClearIt(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	repo := repositories.NewPgApplicationRepository(pool).WithScope(bindTenant(pool))
	ctx := context.Background()
	me := identity.New(uuid.New(), uuid.NewString())
	day := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)
	reminded := func(job uuid.UUID, status string) {
		t.Helper()
		put(t, repo, me, job, status)
		if set, err := repo.SetRemindOn(ctx, me, job, &day); err != nil || set.RemindOn == nil {
			t.Fatalf("remind at %s: %+v %v", status, set, err)
		}
	}
	for _, status := range []string{"applied", "contacted", "interview", "offer"} {
		job := uuid.New()
		reminded(job, status)
		if back := put(t, repo, me, job, "saved"); back.Status != "saved" || back.RemindOn != nil {
			t.Fatalf("back to saved from %s clears the reminder: %+v", status, back)
		}
		reminded(job, status)
		if kept := put(t, repo, me, job, "cv_ready"); kept.Status != status || kept.RemindOn == nil {
			t.Fatalf("a new CV at %s keeps the status and the reminder: %+v", status, kept)
		}
	}
	legacy := uuid.New()
	put(t, repo, me, legacy, "saved")
	if _, err := pool.Exec(ctx, "UPDATE applications SET remind_on = '2027-01-15' WHERE job_id = $1", legacy); err != nil {
		t.Fatal(err)
	}
	if ready := put(t, repo, me, legacy, "cv_ready"); ready.Status != "cv_ready" || ready.RemindOn != nil {
		t.Fatalf("cv_ready from an unsent status clears a reminder: %+v", ready)
	}
}

func TestFollowUpLimitHoldsUnderConcurrentRequests(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	repo := repositories.NewPgApplicationRepository(pool).WithScope(bindTenant(pool))
	me := identity.New(uuid.New(), uuid.NewString())
	job := uuid.New()
	put(t, repo, me, job, "applied")

	var wg sync.WaitGroup
	for range repositories.MaxFollowUps + 5 {
		wg.Go(func() {
			_, _ = repo.AddFollowUp(context.Background(), me, job, models.FollowUpFields{Channel: "email"})
		})
	}
	wg.Wait()
	if count := countFollowUps(t, pool, job); count != repositories.MaxFollowUps {
		t.Fatalf("requests at once stop at the limit: %d", count)
	}
}

func TestFollowUpRoutesUseRealPostgres(t *testing.T) {
	handler, _ := application(t, isolatedSchema(t))
	job := "/api/v1/applications/" + uuid.NewString()
	testutil.Do(t, handler, http.MethodPut, job, map[string]any{"status": "applied"})
	tomorrow := time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)
	status, reminded := testutil.Do(t, handler, http.MethodPut, job+"/remind", map[string]any{"remind_on": tomorrow})
	if status != http.StatusOK || reminded["remind_on"] != tomorrow {
		t.Fatalf("PUT remind: %d %v", status, reminded)
	}
	status, followUp := testutil.Do(t, handler, http.MethodPost, job+"/follow-ups",
		map[string]any{"channel": "email", "sent_at": "2026-12-01T09:00:00+02:00", "note": " Thanked them "})
	if status != http.StatusCreated || followUp["note"] != "Thanked them" || followUp["sent_at"] == nil {
		t.Fatalf("POST follow-up: %d %v", status, followUp)
	}
	_, list := testutil.Do(t, handler, http.MethodGet, "/api/v1/applications", nil)
	item := list["items"].([]any)[0].(map[string]any)
	if item["remind_on"] != nil || len(item["follow_ups"].([]any)) != 1 || item["status"] != "applied" {
		t.Fatalf("GET carries the follow-ups, without the reminder: %v", item)
	}
	if status, _ := testutil.Do(t, handler, http.MethodDelete, job+"/follow-ups/"+followUp["id"].(string), nil); status != http.StatusNoContent {
		t.Fatalf("DELETE follow-up: %d", status)
	}
}

// Rolling back 00106 drops follow_ups and the reminder of applications.
func TestFollowUpsMigrationRollsBack(t *testing.T) {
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
	repo := repositories.NewPgApplicationRepository(pool).WithScope(bindTenant(pool))
	me := identity.New(uuid.New(), uuid.NewString())
	job := uuid.New()
	put(t, repo, me, job, "applied")
	if _, err := repo.AddFollowUp(ctx, me, job, models.FollowUpFields{Channel: "email"}); err != nil {
		t.Fatal(err)
	}
	remindColumns := func() int {
		t.Helper()
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM information_schema.columns WHERE table_schema = $1 "+
			"AND table_name = 'applications' AND column_name = 'remind_on'", schema.Name).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	if !schema.HasTable(t, "follow_ups") || remindColumns() != 1 {
		t.Fatal("up adds follow_ups and remind_on")
	}
	if _, err := migrator.DownTo(ctx, 105); err != nil {
		t.Fatal(err)
	}
	if schema.HasTable(t, "follow_ups") || remindColumns() != 0 {
		t.Fatal("down drops follow_ups and remind_on")
	}
	var policies int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_policies WHERE policyname = 'tenant_isolation_follow_ups' AND schemaname = $1",
		schema.Name).Scan(&policies); err != nil || policies != 0 {
		t.Fatalf("down drops the policy: %d %v", policies, err)
	}
	if _, err := migrator.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
	if !schema.HasTable(t, "follow_ups") || remindColumns() != 1 {
		t.Fatal("up again adds follow_ups and remind_on")
	}
}
