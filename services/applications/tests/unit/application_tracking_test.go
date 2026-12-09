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
	"applications/tests/testutil"
)

func (m *memoryApplications) find(ident identity.IdentityContext, jobID uuid.UUID) *models.Application {
	list := m.applications[ownerKey(ident)]
	for i := range list {
		if list[i].JobID == jobID {
			return &list[i]
		}
	}
	return nil
}

func (m *memoryApplications) SetNote(_ context.Context, ident identity.IdentityContext, jobID uuid.UUID, note *string) (*models.Application, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	application := m.find(ident, jobID)
	if application == nil {
		return nil, nil
	}
	application.Note, application.UpdatedAt = note, time.Now()
	copied := *application
	return &copied, nil
}

func (m *memoryApplications) AddInterview(_ context.Context, ident identity.IdentityContext, jobID uuid.UUID, fields models.InterviewFields) (*models.Interview, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	application := m.find(ident, jobID)
	if application == nil {
		return nil, nil
	}
	if len(application.Interviews) >= repositories.MaxInterviews {
		return nil, repositories.TooManyEntries("interviews", repositories.MaxInterviews)
	}
	now := time.Now()
	interview := interviewOf(uuid.New(), jobID, fields, now)
	application.Interviews = append(application.Interviews, interview)
	if slices.Contains([]string{"saved", "cv_ready", "applied", "contacted"}, application.Status) {
		application.Status, application.InterviewAt = "interview", &now
	}
	application.UpdatedAt = now
	return &interview, nil
}

func (m *memoryApplications) UpdateInterview(_ context.Context, ident identity.IdentityContext, jobID, id uuid.UUID, fields models.InterviewFields) (*models.Interview, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	if application := m.find(ident, jobID); application != nil {
		for i, interview := range application.Interviews {
			if interview.ID == id {
				application.Interviews[i] = interviewOf(id, jobID, fields, interview.CreatedAt)
				application.Interviews[i].UpdatedAt = time.Now()
				return &application.Interviews[i], nil
			}
		}
	}
	return nil, nil
}

func (m *memoryApplications) DeleteInterview(_ context.Context, ident identity.IdentityContext, jobID, id uuid.UUID) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return false, m.fail
	}
	application := m.find(ident, jobID)
	if application == nil {
		return false, nil
	}
	before := len(application.Interviews)
	application.Interviews = slices.DeleteFunc(application.Interviews, func(i models.Interview) bool { return i.ID == id })
	return len(application.Interviews) < before, nil
}

func interviewOf(id, jobID uuid.UUID, fields models.InterviewFields, created time.Time) models.Interview {
	return models.Interview{ID: id, JobID: jobID, Round: fields.Round, Format: fields.Format, StartsAt: fields.StartsAt,
		Minutes: fields.Minutes, Place: fields.Place, WithWhom: fields.WithWhom, Notes: fields.Notes, CreatedAt: created, UpdatedAt: created}
}

func validInterview() map[string]any {
	return map[string]any{"round": "technical", "format": "video", "starts_at": "2026-12-10T14:00:00+02:00", "minutes": 60}
}

func with(base map[string]any, key string, value any) map[string]any {
	copied := map[string]any{}
	for k, v := range base {
		copied[k] = v
	}
	if value == nil {
		delete(copied, key)
	} else {
		copied[key] = value
	}
	return copied
}

func TestTrackingFieldsThroughRoutes(t *testing.T) {
	handler := devApplications(newMemoryApplications())
	job := applicationsPath + "/" + uuid.NewString()
	status, contacted := testutil.Do(t, handler, http.MethodPut, job,
		map[string]any{"status": "contacted", "channel": " phone ", "contact_note": "  Recruiter, Ana  ", "at": "2026-12-01T09:30:00Z"})
	if status != http.StatusOK || contacted["status"] != "contacted" || contacted["contact_channel"] != "phone" ||
		contacted["contact_note"] != "Recruiter, Ana" || contacted["outcome"] != nil || fmt.Sprint(contacted["interviews"]) != "[]" {
		t.Fatalf("contacted: %d %v", status, contacted)
	}
	for _, key := range []string{"contacted_at", "interview_at", "offer_at", "closed_at", "outcome", "contact_channel", "contact_note", "note", "interviews"} {
		if _, ok := contacted[key]; !ok {
			t.Errorf("the application carries %s: %v", key, contacted)
		}
	}
	if _, bare := testutil.Do(t, handler, http.MethodPut, job, map[string]any{"status": "contacted", "contact_note": "   "}); bare["contact_channel"] != nil || bare["contact_note"] != nil {
		t.Fatalf("contacted again replaces the channel and an empty note is null: %v", bare)
	}
	if _, closed := testutil.Do(t, handler, http.MethodPut, job, map[string]any{"status": "closed", "outcome": "no_reply"}); closed["outcome"] != "no_reply" {
		t.Fatalf("closed with its outcome: %v", closed)
	}
	if status, _ := testutil.Do(t, handler, http.MethodPut, job, map[string]any{"status": "offer", "at": time.Now().Add(23 * time.Hour).Format(time.RFC3339)}); status != http.StatusOK {
		t.Fatalf("at up to a day ahead is fine: %d", status)
	}
}

func TestNoteThroughRoutes(t *testing.T) {
	handler := devApplications(newMemoryApplications())
	job := applicationsPath + "/" + uuid.NewString()
	if status, body := testutil.Do(t, handler, http.MethodPut, job+"/note", map[string]any{"note": "x"}); status != http.StatusNotFound || testutil.ErrorCode(body) != "NOT_FOUND" {
		t.Fatalf("a note needs an application: %d %v", status, body)
	}
	testutil.Do(t, handler, http.MethodPut, job, map[string]any{"status": "applied"})
	status, noted := testutil.Do(t, handler, http.MethodPut, job+"/note", map[string]any{"note": "  ask about remote  "})
	if status != http.StatusOK || noted["note"] != "ask about remote" || noted["status"] != "applied" {
		t.Fatalf("note: %d %v", status, noted)
	}
	if _, cleared := testutil.Do(t, handler, http.MethodPut, job+"/note", map[string]any{"note": " "}); cleared["note"] != nil {
		t.Fatalf("an empty note is null: %v", cleared)
	}
	if status, _ := testutil.Do(t, handler, http.MethodPut, job+"/note", map[string]any{"note": strings.Repeat("ă", 4000)}); status != http.StatusOK {
		t.Fatalf("4000 characters fit, whatever their bytes: %d", status)
	}
}

func TestInterviewsThroughRoutes(t *testing.T) {
	repo := newMemoryApplications()
	handler := devApplications(repo)
	jobID := uuid.New()
	job := applicationsPath + "/" + jobID.String()
	if status, body := testutil.Do(t, handler, http.MethodPost, job+"/interviews", validInterview()); status != http.StatusNotFound || testutil.ErrorCode(body) != "NOT_FOUND" {
		t.Fatalf("an interview needs an application: %d %v", status, body)
	}
	testutil.Do(t, handler, http.MethodPut, job, map[string]any{"status": "contacted", "channel": "email"})
	status, created := testutil.Do(t, handler, http.MethodPost, job+"/interviews",
		with(with(validInterview(), "place", "  https://meet.example/abc "), "with_whom", ""))
	if status != http.StatusCreated || created["id"] == nil || created["job_id"] != jobID.String() || created["round"] != "technical" ||
		created["minutes"] != float64(60) || created["place"] != "https://meet.example/abc" || created["with_whom"] != nil || created["notes"] != nil {
		t.Fatalf("POST interview: %d %v", status, created)
	}
	if moved := repo.find(identity.Dev(), jobID); moved.Status != "interview" || moved.InterviewAt == nil {
		t.Fatalf("the first interview moves the application to interview: %+v", moved)
	}
	id := created["id"].(string)
	status, updated := testutil.Do(t, handler, http.MethodPut, job+"/interviews/"+id, with(with(validInterview(), "round", "final"), "notes", " bring portfolio "))
	if status != http.StatusOK || updated["round"] != "final" || updated["notes"] != "bring portfolio" || updated["place"] != nil {
		t.Fatalf("PUT replaces every field: %d %v", status, updated)
	}
	if status, _ := testutil.Do(t, handler, http.MethodPut, job+"/interviews/"+uuid.NewString(), validInterview()); status != http.StatusNotFound {
		t.Fatalf("PUT an unknown interview: %d", status)
	}
	if _, list := testutil.Do(t, handler, http.MethodGet, applicationsPath, nil); len(list["items"].([]any)[0].(map[string]any)["interviews"].([]any)) != 1 {
		t.Fatalf("the list carries the interviews: %v", list)
	}
	if status, _ := testutil.Do(t, handler, http.MethodDelete, job+"/interviews/"+id, nil); status != http.StatusNoContent {
		t.Fatalf("DELETE: %d", status)
	}
	if status, body := testutil.Do(t, handler, http.MethodDelete, job+"/interviews/"+id, nil); status != http.StatusNotFound || testutil.ErrorCode(body) != "NOT_FOUND" {
		t.Fatalf("DELETE again: %d %v", status, body)
	}
	if status, _ := testutil.Do(t, handler, http.MethodDelete, applicationsPath+"/"+uuid.NewString()+"/interviews/"+id, nil); status != http.StatusNotFound {
		t.Fatalf("DELETE without an application: %d", status)
	}
	if repo.find(identity.Dev(), jobID).Status != "interview" {
		t.Fatal("deleting an interview keeps the status")
	}

	for range repositories.MaxInterviews {
		if status, _ := testutil.Do(t, handler, http.MethodPost, job+"/interviews", validInterview()); status != http.StatusCreated {
			t.Fatalf("up to the limit: %d", status)
		}
	}
	status, refused := testutil.Do(t, handler, http.MethodPost, job+"/interviews", validInterview())
	envelope, _ := refused["error"].(map[string]any)
	if status != http.StatusConflict || envelope["code"] != "CONSTRAINT_VIOLATION" ||
		fmt.Sprint(envelope["context"]) != fmt.Sprintf("map[limit:%d reason:too_many_entries]", repositories.MaxInterviews) {
		t.Fatalf("past the limit: %d %v", status, refused)
	}
}

func TestTrackingRequestValidation(t *testing.T) {
	repo := newMemoryApplications()
	handler := devApplications(repo)
	jobID := uuid.New()
	job := applicationsPath + "/" + jobID.String()
	testutil.Do(t, handler, http.MethodPut, job, map[string]any{"status": "applied"})
	interviews := job + "/interviews"
	interview := job + "/interviews/" + uuid.NewString()
	long := func(n int) string { return strings.Repeat("é", n) }
	for _, tc := range []struct {
		method, path string
		payload      any
		field        any
	}{
		{http.MethodPut, job, map[string]any{"status": "closed"}, "outcome"},
		{http.MethodPut, job, map[string]any{"status": "closed", "outcome": "ghosted"}, "outcome"},
		{http.MethodPut, job, map[string]any{"status": "closed", "outcome": ""}, "outcome"},
		{http.MethodPut, job, map[string]any{"status": "applied", "outcome": "rejected"}, "outcome"},
		{http.MethodPut, job, map[string]any{"status": "applied", "channel": "email"}, "channel"},
		{http.MethodPut, job, map[string]any{"status": "contacted", "channel": "fax"}, "channel"},
		{http.MethodPut, job, map[string]any{"status": "interview", "contact_note": "hi"}, "contact_note"},
		{http.MethodPut, job, map[string]any{"status": "contacted", "contact_note": long(1001)}, "contact_note"},
		{http.MethodPut, job, map[string]any{"status": "contacted", "at": "yesterday"}, "at"},
		{http.MethodPut, job, map[string]any{"status": "contacted", "at": "2026-12-01"}, "at"},
		{http.MethodPut, job, map[string]any{"status": "contacted", "at": "1999-12-31T23:59:59Z"}, "at"},
		{http.MethodPut, job, map[string]any{"status": "contacted", "at": time.Now().Add(25 * time.Hour).Format(time.RFC3339)}, "at"},
		{http.MethodPut, job, map[string]any{"status": "contacted", "at": 5}, "at"},
		{http.MethodPut, job + "/note", map[string]any{"note": long(4001)}, "note"},
		{http.MethodPut, job + "/note", map[string]any{"note": 1}, "note"},
		{http.MethodPut, applicationsPath + "/nope/note", map[string]any{"note": "x"}, "job_id"},
		{http.MethodPost, interviews, with(validInterview(), "round", "coffee"), "round"},
		{http.MethodPost, interviews, with(validInterview(), "round", nil), "round"},
		{http.MethodPost, interviews, with(validInterview(), "format", "carrier pigeon"), "format"},
		{http.MethodPost, interviews, with(validInterview(), "starts_at", nil), "starts_at"},
		{http.MethodPost, interviews, with(validInterview(), "starts_at", "2026-12-10 14:00"), "starts_at"},
		{http.MethodPost, interviews, with(validInterview(), "starts_at", "1999-12-31T23:00:00Z"), "starts_at"},
		{http.MethodPost, interviews, with(validInterview(), "starts_at", "2101-01-01T00:00:00Z"), "starts_at"},
		{http.MethodPost, interviews, with(validInterview(), "minutes", nil), "minutes"},
		{http.MethodPost, interviews, with(validInterview(), "minutes", 4), "minutes"},
		{http.MethodPost, interviews, with(validInterview(), "minutes", 601), "minutes"},
		{http.MethodPost, interviews, with(validInterview(), "minutes", "an hour"), "minutes"},
		{http.MethodPost, interviews, with(validInterview(), "place", long(301)), "place"},
		{http.MethodPost, interviews, with(validInterview(), "with_whom", long(301)), "with_whom"},
		{http.MethodPost, interviews, with(validInterview(), "notes", long(4001)), "notes"},
		{http.MethodPost, interviews, "{", nil},
		{http.MethodPost, applicationsPath + "/nope/interviews", validInterview(), "job_id"},
		{http.MethodPut, interview, with(validInterview(), "format", "letter"), "format"},
		{http.MethodPut, interview, "{", nil},
		{http.MethodPut, job + "/interviews/nope", validInterview(), "id"},
		{http.MethodPut, applicationsPath + "/nope/interviews/" + uuid.NewString(), validInterview(), "job_id"},
		{http.MethodDelete, job + "/interviews/nope", nil, "id"},
		{http.MethodPut, job + "/note", "{", nil},
	} {
		status, body := testutil.Do(t, handler, tc.method, tc.path, tc.payload)
		if status != http.StatusUnprocessableEntity || testutil.ErrorCode(body) != "VALIDATION_FAILED" || errorField(body) != tc.field {
			t.Errorf("%s %s %v: %d %v", tc.method, tc.path, tc.payload, status, body)
		}
	}
	if application := repo.find(identity.Dev(), jobID); application.Status != "applied" || len(application.Interviews) != 0 || application.Note != nil {
		t.Fatalf("refused requests change nothing: %+v", application)
	}
	for _, edge := range []map[string]any{
		with(with(with(validInterview(), "minutes", 5), "place", long(300)), "with_whom", long(300)),
		with(with(with(validInterview(), "minutes", 600), "notes", long(4000)), "starts_at", "2100-12-31T23:59:59.5Z"),
		with(validInterview(), "starts_at", "2000-01-01T00:00:00Z"),
	} {
		if status, body := testutil.Do(t, handler, http.MethodPost, interviews, edge); status != http.StatusCreated {
			t.Errorf("limits are inclusive: %d %v", status, body)
		}
	}
	if status, _ := testutil.Do(t, handler, http.MethodPut, job, map[string]any{"status": "contacted", "contact_note": long(1000), "at": "2000-01-01T00:00:00Z"}); status != http.StatusOK {
		t.Errorf("contact_note of 1000 characters and at in 2000: %d", status)
	}
}
