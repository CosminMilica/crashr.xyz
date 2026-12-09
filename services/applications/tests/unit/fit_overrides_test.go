package unit_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"applications/internal/identity"
	"applications/internal/models"
	"applications/tests/testutil"
)

const fitOverridesPath = "/api/v1/fit-overrides"

func (m *memoryApplications) FitOverrides(_ context.Context, ident identity.IdentityContext) ([]models.FitOverride, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	return append([]models.FitOverride{}, m.overrides[ownerKey(ident)]...), nil
}

func (m *memoryApplications) PutFitOverride(_ context.Context, ident identity.IdentityContext, jobID uuid.UUID, fit float64, scoreVersion int) (*models.FitOverride, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	kept := models.FitOverride{JobID: jobID, Fit: fit, ScoreVersion: scoreVersion, KeptAt: time.Now()}
	list := slices.DeleteFunc(m.overrides[ownerKey(ident)], func(o models.FitOverride) bool { return o.JobID == jobID })
	m.overrides[ownerKey(ident)] = append([]models.FitOverride{kept}, list...)
	return &kept, nil
}

func (m *memoryApplications) DeleteFitOverride(_ context.Context, ident identity.IdentityContext, jobID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	m.overrides[ownerKey(ident)] = slices.DeleteFunc(m.overrides[ownerKey(ident)], func(o models.FitOverride) bool { return o.JobID == jobID })
	return nil
}

func overrideJobs(list map[string]any) string {
	var jobs []string
	for _, item := range list["items"].([]any) {
		jobs = append(jobs, item.(map[string]any)["job_id"].(string))
	}
	return fmt.Sprint(jobs)
}

func TestFitOverridesThroughRoutes(t *testing.T) {
	repo := newMemoryApplications()
	handler := devApplications(repo)
	if status, list := testutil.Do(t, handler, http.MethodGet, fitOverridesPath, nil); status != http.StatusOK || fmt.Sprint(list["items"]) != "[]" {
		t.Fatalf("empty list: %d %v", status, list)
	}
	first, second := uuid.NewString(), uuid.NewString()
	status, kept := testutil.Do(t, handler, http.MethodPut, fitOverridesPath+"/"+first, map[string]any{"fit": 3.2, "score_version": 4})
	if status != http.StatusOK || kept["job_id"] != first || kept["fit"] != 3.2 || kept["score_version"] != float64(4) || kept["kept_at"] == nil {
		t.Fatalf("keep anyway: %d %v", status, kept)
	}
	testutil.Do(t, handler, http.MethodPut, fitOverridesPath+"/"+second, map[string]any{"fit": 2, "score_version": 4})
	status, again := testutil.Do(t, handler, http.MethodPut, fitOverridesPath+"/"+first, map[string]any{"fit": 3.40000000001, "score_version": 5})
	if status != http.StatusOK || again["fit"] != 3.4 || again["score_version"] != float64(5) {
		t.Fatalf("keeping again replaces the fit, rounded to one decimal: %d %v", status, again)
	}
	if _, list := testutil.Do(t, handler, http.MethodGet, fitOverridesPath, nil); overrideJobs(list) != fmt.Sprint([]string{first, second}) {
		t.Fatalf("most recent first: %v", list)
	}
	for range 2 {
		if status, _ := testutil.Do(t, handler, http.MethodDelete, fitOverridesPath+"/"+first, nil); status != http.StatusNoContent {
			t.Fatalf("delete: %d", status)
		}
	}
	other := identity.New(uuid.New(), uuid.NewString())
	stranger := applicationsHandler(repo, &other)
	if _, list := testutil.Do(t, stranger, http.MethodGet, fitOverridesPath, nil); fmt.Sprint(list["items"]) != "[]" {
		t.Fatalf("another person sees nothing: %v", list)
	}
	if _, list := testutil.Do(t, handler, http.MethodGet, fitOverridesPath, nil); overrideJobs(list) != fmt.Sprint([]string{second}) {
		t.Fatalf("after delete: %v", list)
	}
}

func TestFitGoesWithTheDecisionScore(t *testing.T) {
	repo := newMemoryApplications()
	handler := devApplications(repo)
	job := uuid.NewString()
	status, saved := testutil.Do(t, handler, http.MethodPut, applicationsPath+"/"+job, map[string]any{"status": "saved", "score": 72, "score_version": 4, "fit": 3.8})
	if status != http.StatusOK || saved["fit"] != 3.8 || saved["score"] != float64(72) {
		t.Fatalf("saved with the fit shown: %d %v", status, saved)
	}
	if _, ready := testutil.Do(t, handler, http.MethodPut, applicationsPath+"/"+job, map[string]any{"status": "cv_ready"}); ready["fit"] != 3.8 {
		t.Fatalf("the fit stays with a later status: %v", ready)
	}
	if _, unscored := testutil.Do(t, handler, http.MethodPut, applicationsPath+"/"+uuid.NewString(), map[string]any{"status": "saved"}); unscored["fit"] != nil {
		t.Fatalf("no fit without one: %v", unscored)
	}
	skipped := uuid.New()
	if status, _ := testutil.Do(t, handler, http.MethodPut, skipsPath+"/"+skipped.String(), map[string]any{"score": 31, "score_version": 4, "fit": 1.6}); status != http.StatusNoContent ||
		*repo.skipScores[skipped].Fit != 1.6 {
		t.Fatalf("skipped with the fit shown: %d %v", status, repo.skipScores)
	}
}

func TestFitValidation(t *testing.T) {
	handler := devApplications(newMemoryApplications())
	job := uuid.NewString()
	scored := func(extra map[string]any) map[string]any {
		body := map[string]any{"status": "saved", "score": 50, "score_version": 4}
		for key, value := range extra {
			body[key] = value
		}
		return body
	}
	for _, tc := range []struct {
		method, path string
		payload      any
		field        any
	}{
		{http.MethodPut, applicationsPath + "/" + job, map[string]any{"status": "saved", "fit": 4}, "fit"},
		{http.MethodPut, applicationsPath + "/" + job, scored(map[string]any{"fit": 0.9}), "fit"},
		{http.MethodPut, applicationsPath + "/" + job, scored(map[string]any{"fit": 5.1}), "fit"},
		{http.MethodPut, applicationsPath + "/" + job, scored(map[string]any{"fit": 3.25}), "fit"},
		{http.MethodPut, applicationsPath + "/" + job, scored(map[string]any{"fit": "4"}), "fit"},
		{http.MethodPut, applicationsPath + "/" + job, map[string]any{"status": "saved", "score_version": 4, "fit": 4}, "score"},
		{http.MethodPut, skipsPath + "/" + job, map[string]any{"fit": 2}, "fit"},
		{http.MethodPut, skipsPath + "/" + job, map[string]any{"score": 20, "score_version": 4, "fit": 6}, "fit"},
		{http.MethodPut, fitOverridesPath + "/" + job, map[string]any{"score_version": 4}, "fit"},
		{http.MethodPut, fitOverridesPath + "/" + job, map[string]any{"fit": 0, "score_version": 4}, "fit"},
		{http.MethodPut, fitOverridesPath + "/" + job, map[string]any{"fit": 4.55, "score_version": 4}, "fit"},
		{http.MethodPut, fitOverridesPath + "/" + job, map[string]any{"fit": 4}, "score_version"},
		{http.MethodPut, fitOverridesPath + "/" + job, map[string]any{"fit": 4, "score_version": 0}, "score_version"},
		{http.MethodPut, fitOverridesPath + "/" + job, map[string]any{"fit": 4, "score_version": 40000}, "score_version"},
		{http.MethodPut, fitOverridesPath + "/" + job, map[string]any{"fit": 4, "score_version": 1.5}, "score_version"},
		{http.MethodPut, fitOverridesPath + "/" + job, "{", nil},
		{http.MethodPut, fitOverridesPath + "/nope", map[string]any{"fit": 4, "score_version": 4}, "job_id"},
		{http.MethodDelete, fitOverridesPath + "/nope", nil, "job_id"},
	} {
		status, body := testutil.Do(t, handler, tc.method, tc.path, tc.payload)
		if status != http.StatusUnprocessableEntity || testutil.ErrorCode(body) != "VALIDATION_FAILED" || errorField(body) != tc.field {
			t.Errorf("%s %s %v: %d %v", tc.method, tc.path, tc.payload, status, body)
		}
	}
	for _, edge := range []float64{1, 5, 4.1} {
		if status, body := testutil.Do(t, handler, http.MethodPut, fitOverridesPath+"/"+job, map[string]any{"fit": edge, "score_version": 1}); status != http.StatusOK || body["fit"] != edge {
			t.Errorf("fit %v: %d %v", edge, status, body)
		}
	}
}
