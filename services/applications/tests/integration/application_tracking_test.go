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

func change(t *testing.T, repo *repositories.PgApplicationRepository, ident identity.IdentityContext, job uuid.UUID, c models.StatusChange) models.Application {
	t.Helper()
	application, err := repo.Put(context.Background(), ident, job, c)
	if err != nil {
		t.Fatalf("put %s: %v", c.Status, err)
	}
	return *application
}

func ref[T any](value T) *T { return &value }

func sameTime(a, b *time.Time) bool { return a != nil && b != nil && a.Equal(*b) }

func interviewAt(startsAt time.Time) models.InterviewFields {
	return models.InterviewFields{Round: "hr", Format: "phone", StartsAt: startsAt, Minutes: 30}
}

func TestTrackingStatusRules(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	repo := repositories.NewPgApplicationRepository(pool).WithScope(bindTenant(pool))
	me := identity.New(uuid.New(), uuid.NewString())
	job := uuid.New()
	yesterday := time.Now().Add(-24 * time.Hour).Truncate(time.Second)

	applied := put(t, repo, me, job, "applied")
	contacted := change(t, repo, me, job, models.StatusChange{Status: "contacted", Channel: ref("linkedin"), ContactNote: ref("Ana, HR"), At: &yesterday})
	if contacted.Status != "contacted" || !sameTime(contacted.ContactedAt, &yesterday) || *contacted.ContactChannel != "linkedin" ||
		*contacted.ContactNote != "Ana, HR" || !sameTime(contacted.AppliedAt, applied.AppliedAt) || len(contacted.Interviews) != 0 {
		t.Fatalf("contacted takes at, the channel and its note: %+v", contacted)
	}
	again := change(t, repo, me, job, models.StatusChange{Status: "contacted", At: ref(time.Now().Add(-48 * time.Hour))})
	if !sameTime(again.ContactedAt, &yesterday) || again.ContactChannel != nil || again.ContactNote != nil {
		t.Fatalf("contacted again keeps its timestamp and replaces the channel and note: %+v", again)
	}
	contacted = change(t, repo, me, job, models.StatusChange{Status: "contacted", Channel: ref("email")})
	newCV := put(t, repo, me, job, "cv_ready")
	if newCV.Status != "contacted" || !after(newCV.CVReadyAt, yesterday) || *newCV.ContactChannel != "email" {
		t.Fatalf("a new CV keeps a later status: %+v", newCV)
	}
	interview := put(t, repo, me, job, "interview")
	offer := put(t, repo, me, job, "offer")
	if interview.InterviewAt == nil || offer.OfferAt == nil || !sameTime(offer.InterviewAt, interview.InterviewAt) || *offer.ContactChannel != "email" {
		t.Fatalf("later statuses keep the channel and earlier timestamps: %+v %+v", interview, offer)
	}
	closed := change(t, repo, me, job, models.StatusChange{Status: "closed", Outcome: ref("rejected")})
	if closed.Status != "closed" || *closed.Outcome != "rejected" || closed.ClosedAt == nil || !sameTime(closed.OfferAt, offer.OfferAt) {
		t.Fatalf("closed with its outcome: %+v", closed)
	}
	cvOnClosed := put(t, repo, me, job, "cv_ready")
	if cvOnClosed.Status != "closed" || *cvOnClosed.Outcome != "rejected" || !sameTime(cvOnClosed.ClosedAt, closed.ClosedAt) {
		t.Fatalf("a new CV keeps a closed application closed, with its outcome: %+v", cvOnClosed)
	}
	reclosed := change(t, repo, me, job, models.StatusChange{Status: "closed", Outcome: ref("accepted"), At: &yesterday})
	if *reclosed.Outcome != "accepted" || !sameTime(reclosed.ClosedAt, closed.ClosedAt) {
		t.Fatalf("closing again corrects the outcome and ignores at: %+v", reclosed)
	}
	reopened := put(t, repo, me, job, "offer")
	if reopened.Status != "offer" || reopened.Outcome != nil || !sameTime(reopened.ClosedAt, closed.ClosedAt) || !sameTime(reopened.OfferAt, offer.OfferAt) ||
		!sameTime(reopened.ContactedAt, contacted.ContactedAt) {
		t.Fatalf("leaving closed clears the outcome and keeps every timestamp: %+v", reopened)
	}
	backToApplied := put(t, repo, me, job, "applied")
	if !sameTime(backToApplied.AppliedAt, applied.AppliedAt) || !sameTime(backToApplied.OfferAt, offer.OfferAt) {
		t.Fatalf("an undo keeps the date the status was first reached: %+v", backToApplied)
	}
	redated := change(t, repo, me, job, models.StatusChange{Status: "contacted", At: &yesterday})
	if !sameTime(redated.ContactedAt, &yesterday) {
		t.Fatalf("at replaces the date a status was first reached: %+v", redated)
	}
	closedAgain := change(t, repo, me, job, models.StatusChange{Status: "closed", Outcome: ref("no_reply")})
	if !after(closedAgain.ClosedAt, *closed.ClosedAt) {
		t.Fatalf("closing again after a reopen takes a new closed_at: %+v", closedAgain)
	}
	ctx := context.Background()
	talks := uuid.New()
	put(t, repo, me, talks, "applied")
	if _, err := repo.AddInterview(ctx, me, talks, interviewAt(time.Now().Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	first := put(t, repo, me, talks, "applied")
	if _, err := repo.AddInterview(ctx, me, talks, interviewAt(time.Now().Add(2*time.Hour))); err != nil {
		t.Fatal(err)
	}
	if again, _ := repo.List(ctx, me); again[0].JobID != talks || again[0].Status != "interview" || !sameTime(again[0].InterviewAt, first.InterviewAt) {
		t.Fatalf("an interview after going back keeps the first interview_at: %+v", again[0])
	}

	fresh := change(t, repo, me, uuid.New(), models.StatusChange{Status: "closed", Outcome: ref("no_reply"), At: &yesterday})
	if !sameTime(fresh.ClosedAt, &yesterday) || fresh.SavedAt != nil || fresh.AppliedAt != nil || fresh.ContactedAt != nil {
		t.Fatalf("a new application takes at for its status: %+v", fresh)
	}
	for name, refusedChange := range map[string]models.StatusChange{
		"closed without an outcome": {Status: "closed"},
		"an unknown outcome":        {Status: "closed", Outcome: ref("ghosted")},
		"an unknown channel":        {Status: "contacted", Channel: ref("fax")},
	} {
		if _, err := repo.Put(context.Background(), me, uuid.New(), refusedChange); err == nil {
			t.Errorf("the database refuses %s", name)
		}
	}
	if _, err := pool.Exec(context.Background(), "INSERT INTO applications (customer_id, subject, job_id, status, outcome) "+
		"VALUES ($1, 'me', $2, 'saved', 'accepted')", me.TenantID, uuid.New()); err == nil {
		t.Error("the database refuses an outcome without closed")
	}
}

func TestNotes(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	repo := repositories.NewPgApplicationRepository(pool).WithScope(bindTenant(pool))
	ctx := context.Background()
	me := identity.New(uuid.New(), uuid.NewString())
	job := uuid.New()

	if missing, err := repo.SetNote(ctx, me, job, ref("x")); err != nil || missing != nil {
		t.Fatalf("no application, no note: %+v %v", missing, err)
	}
	applied := put(t, repo, me, job, "applied")
	noted, err := repo.SetNote(ctx, me, job, ref("follow up on Monday"))
	if err != nil || *noted.Note != "follow up on Monday" || noted.Status != "applied" || !noted.UpdatedAt.After(applied.UpdatedAt) ||
		!sameTime(noted.AppliedAt, applied.AppliedAt) || noted.Interviews == nil {
		t.Fatalf("the note changes nothing else but updated_at: %+v %v", noted, err)
	}
	if kept := put(t, repo, me, job, "contacted"); kept.Note == nil {
		t.Fatalf("a status change keeps the note: %+v", kept)
	}
	if cleared, err := repo.SetNote(ctx, me, job, nil); err != nil || cleared.Note != nil {
		t.Fatalf("clear: %+v %v", cleared, err)
	}
}

func TestInterviews(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	repo := repositories.NewPgApplicationRepository(pool).WithScope(bindTenant(pool))
	ctx := context.Background()
	me := identity.New(uuid.New(), uuid.NewString())
	job, other := uuid.New(), uuid.New()
	monday := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

	if missing, err := repo.AddInterview(ctx, me, job, interviewAt(monday)); err != nil || missing != nil {
		t.Fatalf("no application, no interview: %+v %v", missing, err)
	}
	applied := put(t, repo, me, job, "applied")
	fields := models.InterviewFields{Round: "technical", Format: "onsite", StartsAt: monday.Add(48 * time.Hour), Minutes: 90,
		Place: ref("Str. Lunga 1"), WithWhom: ref("Ana, Bogdan"), Notes: ref("system design")}
	later, err := repo.AddInterview(ctx, me, job, fields)
	if err != nil || later.ID == uuid.Nil || later.JobID != job || later.Round != "technical" || later.Format != "onsite" ||
		!later.StartsAt.Equal(fields.StartsAt) || later.Minutes != 90 || *later.Place != "Str. Lunga 1" || *later.WithWhom != "Ana, Bogdan" ||
		*later.Notes != "system design" || later.CreatedAt.IsZero() || !later.CreatedAt.Equal(later.UpdatedAt) {
		t.Fatalf("add: %+v %v", later, err)
	}
	earlier, err := repo.AddInterview(ctx, me, job, interviewAt(monday))
	if err != nil || earlier.Place != nil || earlier.WithWhom != nil || earlier.Notes != nil {
		t.Fatalf("add without the optional fields: %+v %v", earlier, err)
	}
	list, err := repo.List(ctx, me)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %+v %v", list, err)
	}
	moved := list[0]
	if moved.Status != "interview" || moved.InterviewAt == nil || !moved.UpdatedAt.After(applied.UpdatedAt) ||
		len(moved.Interviews) != 2 || moved.Interviews[0].ID != earlier.ID || moved.Interviews[1].ID != later.ID {
		t.Fatalf("the first interview moves the application to interview; interviews sorted by starts_at: %+v", moved)
	}
	if second, _ := repo.List(ctx, me); !sameTime(second[0].InterviewAt, moved.InterviewAt) {
		t.Fatal("listing does not move anything")
	}
	if withInterviews := put(t, repo, me, job, "offer"); len(withInterviews.Interviews) != 2 {
		t.Fatalf("PUT returns the interviews: %+v", withInterviews)
	}
	if _, err := repo.AddInterview(ctx, me, job, interviewAt(monday.Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	if stays, _ := repo.List(ctx, me); stays[0].Status != "offer" || !sameTime(stays[0].InterviewAt, moved.InterviewAt) {
		t.Fatalf("an offer stays an offer: %+v", stays[0])
	}

	updated, err := repo.UpdateInterview(ctx, me, job, earlier.ID, fields)
	if err != nil || updated.ID != earlier.ID || updated.Round != "technical" || *updated.Notes != "system design" ||
		!updated.CreatedAt.Equal(earlier.CreatedAt) || !updated.UpdatedAt.After(earlier.UpdatedAt) {
		t.Fatalf("update replaces the fields: %+v %v", updated, err)
	}
	put(t, repo, me, other, "applied")
	for name, id := range map[string]uuid.UUID{"an unknown id": uuid.New(), "an id of another application": earlier.ID} {
		target := job
		if name == "an id of another application" {
			target = other
		}
		if missing, err := repo.UpdateInterview(ctx, me, target, id, fields); err != nil || missing != nil {
			t.Fatalf("update %s: %+v %v", name, missing, err)
		}
		if removed, err := repo.DeleteInterview(ctx, me, target, id); err != nil || removed {
			t.Fatalf("delete %s: %v %v", name, removed, err)
		}
	}
	if removed, err := repo.DeleteInterview(ctx, me, job, earlier.ID); err != nil || !removed {
		t.Fatalf("delete: %v %v", removed, err)
	}
	if stays, _ := repo.List(ctx, me); stays[1].Status != "offer" || len(stays[1].Interviews) != 2 || len(stays[0].Interviews) != 0 {
		t.Fatalf("deleting an interview keeps the status: %+v", stays)
	}
	if _, err := repo.UpdateInterview(ctx, me, job, later.ID, models.InterviewFields{Round: "lunch", Format: "video", StartsAt: monday, Minutes: 30}); err == nil {
		t.Fatal("the database refuses an unknown round")
	}

	for range repositories.MaxInterviews - 2 {
		if _, err := repo.AddInterview(ctx, me, job, interviewAt(monday)); err != nil {
			t.Fatal(err)
		}
	}
	_, err = repo.AddInterview(ctx, me, job, interviewAt(monday))
	var refused *apperrors.Error
	if !errors.As(err, &refused) || refused.Code != apperrors.ConstraintViolation || refused.Context["reason"] != "too_many_entries" ||
		refused.Context["limit"] != repositories.MaxInterviews {
		t.Fatalf("past the limit: %v", err)
	}

	if removed, err := repo.Delete(ctx, me, job); err != nil || !removed {
		t.Fatalf("delete the application: %v %v", removed, err)
	}
	if left := countInterviews(t, pool, job); left != 0 {
		t.Fatalf("the interviews go with the application: %d left", left)
	}
}

func countInterviews(t *testing.T, pool *pgxpool.Pool, job uuid.UUID) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT COUNT(*) FROM interviews WHERE job_id = $1", job).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestInterviewLimitHoldsUnderConcurrentRequests(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	repo := repositories.NewPgApplicationRepository(pool).WithScope(bindTenant(pool))
	me := identity.New(uuid.New(), uuid.NewString())
	job := uuid.New()
	put(t, repo, me, job, "applied")

	var wg sync.WaitGroup
	for range repositories.MaxInterviews + 5 {
		wg.Go(func() { _, _ = repo.AddInterview(context.Background(), me, job, interviewAt(time.Now())) })
	}
	wg.Wait()
	if count := countInterviews(t, pool, job); count != repositories.MaxInterviews {
		t.Fatalf("requests at once stop at the limit: %d", count)
	}
}

func TestTrackingRoutesUseRealPostgres(t *testing.T) {
	handler, _ := application(t, isolatedSchema(t))
	job := "/api/v1/applications/" + uuid.NewString()
	testutil.Do(t, handler, http.MethodPut, job, map[string]any{"status": "applied"})
	status, interview := testutil.Do(t, handler, http.MethodPost, job+"/interviews",
		map[string]any{"round": "hr", "format": "video", "starts_at": "2026-12-10T14:00:00+02:00", "minutes": 45})
	if status != http.StatusCreated || interview["starts_at"] == nil {
		t.Fatalf("POST interview: %d %v", status, interview)
	}
	status, noted := testutil.Do(t, handler, http.MethodPut, job+"/note", map[string]any{"note": "salary?"})
	if status != http.StatusOK || noted["status"] != "interview" || noted["note"] != "salary?" || len(noted["interviews"].([]any)) != 1 {
		t.Fatalf("PUT note: %d %v", status, noted)
	}
	if status, _ := testutil.Do(t, handler, http.MethodDelete, job+"/interviews/"+interview["id"].(string), nil); status != http.StatusNoContent {
		t.Fatalf("DELETE interview: %d", status)
	}
}

// Rolling back 00103 folds the new statuses into applied, so the old status check holds again.
func TestTrackingMigrationRollsBack(t *testing.T) {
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
	if _, err := repo.AddInterview(ctx, me, job, interviewAt(time.Now())); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.DownTo(ctx, 102); err != nil {
		t.Fatal(err)
	}
	if schema.HasTable(t, "interviews") {
		t.Fatal("down drops interviews")
	}
	var status string
	if err := pool.QueryRow(ctx, "SELECT status FROM applications WHERE job_id = $1", job).Scan(&status); err != nil || status != "applied" {
		t.Fatalf("down folds interview into applied: %q %v", status, err)
	}
	if _, err := migrator.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
}
