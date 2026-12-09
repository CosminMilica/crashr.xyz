package unit_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"applications/internal/data/repositories"
	"applications/internal/identity"
	"applications/internal/models"
	"applications/internal/services"
	"applications/tests/testutil"
)

func (m *memoryApplications) AddFollowUp(_ context.Context, ident identity.IdentityContext, jobID uuid.UUID, fields models.FollowUpFields) (*models.FollowUp, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	application := m.find(ident, jobID)
	if application == nil {
		return nil, nil
	}
	if !repositories.Sent(application.Status) {
		return nil, repositories.NotSent()
	}
	if len(application.FollowUps) >= repositories.MaxFollowUps {
		return nil, repositories.TooManyEntries("follow-ups", repositories.MaxFollowUps)
	}
	now := time.Now()
	sentAt := now
	if fields.SentAt != nil {
		sentAt = *fields.SentAt
	}
	followUp := models.FollowUp{ID: uuid.New(), JobID: jobID, SentAt: sentAt, Channel: fields.Channel, Note: fields.Note, CreatedAt: now}
	application.FollowUps = append(application.FollowUps, followUp)
	application.RemindOn, application.UpdatedAt = nil, now
	return &followUp, nil
}

func (m *memoryApplications) DeleteFollowUp(_ context.Context, ident identity.IdentityContext, jobID, id uuid.UUID) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return false, m.fail
	}
	application := m.find(ident, jobID)
	if application == nil {
		return false, nil
	}
	before := len(application.FollowUps)
	application.FollowUps = slices.DeleteFunc(application.FollowUps, func(f models.FollowUp) bool { return f.ID == id })
	return len(application.FollowUps) < before, nil
}

func (m *memoryApplications) SetRemindOn(_ context.Context, ident identity.IdentityContext, jobID uuid.UUID, day *time.Time) (*models.Application, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	application := m.find(ident, jobID)
	if application == nil {
		return nil, nil
	}
	if day != nil && !repositories.Sent(application.Status) {
		return nil, repositories.NotSent()
	}
	application.RemindOn = nil
	if day != nil {
		formatted := day.Format(time.DateOnly)
		application.RemindOn = &formatted
	}
	application.UpdatedAt = time.Now()
	copied := *application
	return &copied, nil
}

// utcDay is today in UTC moved by days, as "YYYY-MM-DD".
func utcDay(days int) string {
	return time.Now().UTC().AddDate(0, 0, days).Format(time.DateOnly)
}

func conflictReason(t *testing.T, status int, body map[string]any) any {
	t.Helper()
	envelope, _ := body["error"].(map[string]any)
	if status != http.StatusConflict || envelope["code"] != "CONSTRAINT_VIOLATION" {
		t.Fatalf("expected 409 CONSTRAINT_VIOLATION: %d %v", status, body)
	}
	details, _ := envelope["context"].(map[string]any)
	return details["reason"]
}

func TestFollowUpsThroughRoutes(t *testing.T) {
	repo := newMemoryApplications()
	handler := devApplications(repo)
	jobID := uuid.New()
	job := applicationsPath + "/" + jobID.String()
	followUps := job + "/follow-ups"
	if status, body := testutil.Do(t, handler, http.MethodPost, followUps, map[string]any{"channel": "email"}); status != http.StatusNotFound || testutil.ErrorCode(body) != "NOT_FOUND" {
		t.Fatalf("a follow-up needs an application: %d %v", status, body)
	}
	for _, unsent := range []map[string]any{{"status": "saved"}, {"status": "cv_ready"}, {"status": "closed", "outcome": "withdrew"}} {
		testutil.Do(t, handler, http.MethodPut, job, unsent)
		status, body := testutil.Do(t, handler, http.MethodPost, followUps, map[string]any{"channel": "email"})
		if reason := conflictReason(t, status, body); reason != "not_sent" || fmt.Sprint(body["error"].(map[string]any)["context"]) != "map[reason:not_sent]" {
			t.Fatalf("no follow-up at %s: %v", unsent["status"], body)
		}
	}
	status, fresh := testutil.Do(t, handler, http.MethodPut, job, map[string]any{"status": "applied"})
	if status != http.StatusOK || fresh["remind_on"] != nil || fmt.Sprint(fresh["follow_ups"]) != "[]" {
		t.Fatalf("an application carries remind_on and follow_ups: %d %v", status, fresh)
	}
	for _, key := range []string{"remind_on", "follow_ups"} {
		if _, ok := fresh[key]; !ok {
			t.Errorf("the application carries %s: %v", key, fresh)
		}
	}
	testutil.Do(t, handler, http.MethodPut, job+"/remind", map[string]any{"remind_on": utcDay(3)})
	before := repo.find(identity.Dev(), jobID).UpdatedAt

	status, created := testutil.Do(t, handler, http.MethodPost, followUps, map[string]any{"channel": " linkedin ", "note": "  Short message  "})
	if status != http.StatusCreated || created["id"] == nil || created["job_id"] != jobID.String() || created["channel"] != "linkedin" ||
		created["note"] != "Short message" || created["sent_at"] == nil || created["created_at"] == nil {
		t.Fatalf("POST follow-up: %d %v", status, created)
	}
	after := repo.find(identity.Dev(), jobID)
	if after.Status != "applied" || after.RemindOn != nil || !after.UpdatedAt.After(before) {
		t.Fatalf("a follow-up keeps the status, clears remind_on and moves updated_at: %+v", after)
	}
	status, dated := testutil.Do(t, handler, http.MethodPost, followUps, map[string]any{"channel": "phone", "sent_at": "2026-12-01T09:00:00+02:00", "note": " "})
	if status != http.StatusCreated || dated["note"] != nil || dated["sent_at"] != "2026-12-01T09:00:00+02:00" {
		t.Fatalf("POST with sent_at and an empty note: %d %v", status, dated)
	}
	if _, list := testutil.Do(t, handler, http.MethodGet, applicationsPath, nil); len(list["items"].([]any)[0].(map[string]any)["follow_ups"].([]any)) != 2 {
		t.Fatalf("the list carries the follow-ups: %v", list)
	}

	id := created["id"].(string)
	deletedAt := repo.find(identity.Dev(), jobID).UpdatedAt
	if status, _ := testutil.Do(t, handler, http.MethodDelete, followUps+"/"+id, nil); status != http.StatusNoContent {
		t.Fatalf("DELETE: %d", status)
	}
	if !repo.find(identity.Dev(), jobID).UpdatedAt.Equal(deletedAt) {
		t.Fatal("deleting a follow-up keeps updated_at")
	}
	if status, body := testutil.Do(t, handler, http.MethodDelete, followUps+"/"+id, nil); status != http.StatusNotFound || testutil.ErrorCode(body) != "NOT_FOUND" {
		t.Fatalf("DELETE again: %d %v", status, body)
	}
	if status, _ := testutil.Do(t, handler, http.MethodDelete, applicationsPath+"/"+uuid.NewString()+"/follow-ups/"+id, nil); status != http.StatusNotFound {
		t.Fatalf("DELETE without an application: %d", status)
	}

	for range repositories.MaxFollowUps - 1 {
		if status, _ := testutil.Do(t, handler, http.MethodPost, followUps, map[string]any{"channel": "other"}); status != http.StatusCreated {
			t.Fatalf("up to the limit: %d", status)
		}
	}
	status, refused := testutil.Do(t, handler, http.MethodPost, followUps, map[string]any{"channel": "other"})
	if conflictReason(t, status, refused) != "too_many_entries" ||
		fmt.Sprint(refused["error"].(map[string]any)["context"]) != fmt.Sprintf("map[limit:%d reason:too_many_entries]", repositories.MaxFollowUps) {
		t.Fatalf("past the limit: %d %v", status, refused)
	}

	for _, sent := range []map[string]any{{"status": "contacted"}, {"status": "interview"}, {"status": "offer"}} {
		other := applicationsPath + "/" + uuid.NewString()
		testutil.Do(t, handler, http.MethodPut, other, sent)
		if status, body := testutil.Do(t, handler, http.MethodPost, other+"/follow-ups", map[string]any{"channel": "email"}); status != http.StatusCreated {
			t.Errorf("a follow-up at %s: %d %v", sent["status"], status, body)
		}
	}
	if status, _ := testutil.Do(t, handler, http.MethodDelete, job, nil); status != http.StatusNoContent || repo.find(identity.Dev(), jobID) != nil {
		t.Fatalf("deleting the application takes its follow-ups: %d", status)
	}
}

func TestRemindThroughRoutes(t *testing.T) {
	repo := newMemoryApplications()
	handler := devApplications(repo)
	jobID := uuid.New()
	job := applicationsPath + "/" + jobID.String()
	remind := job + "/remind"
	if status, body := testutil.Do(t, handler, http.MethodPut, remind, map[string]any{"remind_on": utcDay(1)}); status != http.StatusNotFound || testutil.ErrorCode(body) != "NOT_FOUND" {
		t.Fatalf("a reminder needs an application: %d %v", status, body)
	}
	testutil.Do(t, handler, http.MethodPut, job, map[string]any{"status": "saved"})
	if status, body := testutil.Do(t, handler, http.MethodPut, remind, map[string]any{"remind_on": utcDay(1)}); conflictReason(t, status, body) != "not_sent" {
		t.Fatalf("no reminder at saved: %v", body)
	}
	if status, cleared := testutil.Do(t, handler, http.MethodPut, remind, map[string]any{"remind_on": nil}); status != http.StatusOK || cleared["remind_on"] != nil {
		t.Fatalf("null is always allowed: %d %v", status, cleared)
	}

	testutil.Do(t, handler, http.MethodPut, job, map[string]any{"status": "applied"})
	before := repo.find(identity.Dev(), jobID).UpdatedAt
	for _, day := range []string{utcDay(-1), utcDay(0), utcDay(services.RemindDaysAhead)} {
		status, set := testutil.Do(t, handler, http.MethodPut, remind, map[string]any{"remind_on": day})
		if status != http.StatusOK || set["remind_on"] != day || set["status"] != "applied" || set["job_id"] != jobID.String() {
			t.Fatalf("PUT remind %s: %d %v", day, status, set)
		}
	}
	if !repo.find(identity.Dev(), jobID).UpdatedAt.After(before) {
		t.Fatal("a reminder moves updated_at")
	}
	if _, closed := testutil.Do(t, handler, http.MethodPut, job, map[string]any{"status": "closed", "outcome": "no_reply"}); closed["remind_on"] != nil {
		t.Fatalf("closing clears the reminder: %v", closed)
	}
	if status, body := testutil.Do(t, handler, http.MethodPut, remind, map[string]any{"remind_on": utcDay(2)}); conflictReason(t, status, body) != "not_sent" {
		t.Fatalf("no reminder at closed: %v", body)
	}
	if status, _ := testutil.Do(t, handler, http.MethodPut, remind, map[string]any{}); status != http.StatusOK {
		t.Fatalf("clearing at closed: %d", status)
	}
}

func TestFollowUpRequestValidation(t *testing.T) {
	repo := newMemoryApplications()
	handler := devApplications(repo)
	jobID := uuid.New()
	job := applicationsPath + "/" + jobID.String()
	testutil.Do(t, handler, http.MethodPut, job, map[string]any{"status": "applied"})
	followUps, remind := job+"/follow-ups", job+"/remind"
	long := func(n int) string { return strings.Repeat("é", n) }
	email := map[string]any{"channel": "email"}
	for _, tc := range []struct {
		method, path string
		payload      any
		field        any
	}{
		{http.MethodPost, followUps, map[string]any{}, "channel"},
		{http.MethodPost, followUps, map[string]any{"channel": "fax"}, "channel"},
		{http.MethodPost, followUps, map[string]any{"channel": "EMAIL"}, "channel"},
		{http.MethodPost, followUps, map[string]any{"channel": 1}, "channel"},
		{http.MethodPost, followUps, with(email, "note", long(1001)), "note"},
		{http.MethodPost, followUps, with(email, "note", 1), "note"},
		{http.MethodPost, followUps, with(email, "sent_at", "yesterday"), "sent_at"},
		{http.MethodPost, followUps, with(email, "sent_at", ""), "sent_at"},
		{http.MethodPost, followUps, with(email, "sent_at", "2026-12-01T09:00:00"), "sent_at"},
		{http.MethodPost, followUps, with(email, "sent_at", "2026-12-01"), "sent_at"},
		{http.MethodPost, followUps, with(email, "sent_at", "1999-12-31T23:59:59Z"), "sent_at"},
		{http.MethodPost, followUps, with(email, "sent_at", time.Now().Add(25*time.Hour).Format(time.RFC3339)), "sent_at"},
		{http.MethodPost, followUps, with(email, "sent_at", 5), "sent_at"},
		{http.MethodPost, followUps, "{", nil},
		{http.MethodPost, applicationsPath + "/nope/follow-ups", email, "job_id"},
		{http.MethodDelete, followUps + "/nope", nil, "id"},
		{http.MethodDelete, applicationsPath + "/nope/follow-ups/" + uuid.NewString(), nil, "job_id"},
		{http.MethodPut, remind, map[string]any{"remind_on": "tomorrow"}, "remind_on"},
		{http.MethodPut, remind, map[string]any{"remind_on": ""}, "remind_on"},
		{http.MethodPut, remind, map[string]any{"remind_on": "2026-13-01"}, "remind_on"},
		{http.MethodPut, remind, map[string]any{"remind_on": "2027-02-30"}, "remind_on"},
		{http.MethodPut, remind, map[string]any{"remind_on": "2026-12-9"}, "remind_on"},
		{http.MethodPut, remind, map[string]any{"remind_on": utcDay(0) + "T00:00:00Z"}, "remind_on"},
		{http.MethodPut, remind, map[string]any{"remind_on": utcDay(-2)}, "remind_on"},
		{http.MethodPut, remind, map[string]any{"remind_on": utcDay(services.RemindDaysAhead + 1)}, "remind_on"},
		{http.MethodPut, remind, map[string]any{"remind_on": 20261209}, "remind_on"},
		{http.MethodPut, remind, "{", nil},
		{http.MethodPut, applicationsPath + "/nope/remind", map[string]any{"remind_on": nil}, "job_id"},
	} {
		status, body := testutil.Do(t, handler, tc.method, tc.path, tc.payload)
		if status != http.StatusUnprocessableEntity || testutil.ErrorCode(body) != "VALIDATION_FAILED" || errorField(body) != tc.field {
			t.Errorf("%s %s %v: %d %v", tc.method, tc.path, tc.payload, status, body)
		}
	}
	if application := repo.find(identity.Dev(), jobID); len(application.FollowUps) != 0 || application.RemindOn != nil {
		t.Fatalf("refused requests change nothing: %+v", application)
	}
	for _, edge := range []map[string]any{
		with(email, "note", long(1000)),
		with(email, "sent_at", "2000-01-01T00:00:00Z"),
		with(email, "sent_at", time.Now().Add(23*time.Hour).Format(time.RFC3339)),
	} {
		if status, body := testutil.Do(t, handler, http.MethodPost, followUps, edge); status != http.StatusCreated {
			t.Errorf("limits are inclusive: %d %v", status, body)
		}
	}
}
