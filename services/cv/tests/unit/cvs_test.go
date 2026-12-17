package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"cv/internal/apperrors"
	"cv/internal/cvdoc"
	"cv/internal/data/repositories"
	"cv/internal/identity"
	"cv/internal/models"
	"cv/internal/routes"
	"cv/internal/services"
	"cv/internal/writer"
	"cv/tests/testutil"
)

const (
	cvsPath = "/api/v1/cvs"
	jobID   = "00000000-0000-4000-8000-000000000001"
)

type okPinger struct{}

func (okPinger) Ping(context.Context) error { return nil }

// memoryCvs is an in-memory CvRepository keyed by owner, newest first.
type memoryCvs struct {
	mu      sync.Mutex
	cvs     map[string][]models.Cv
	sources map[uuid.UUID]repositories.NewCv
	last    repositories.NewCv
	fail    error
}

func newMemoryCvs() *memoryCvs {
	return &memoryCvs{cvs: map[string][]models.Cv{}, sources: map[uuid.UUID]repositories.NewCv{}}
}

func ownerKey(ident identity.IdentityContext) string {
	return ident.TenantID.String() + "/" + ident.Subject
}

func (m *memoryCvs) Create(_ context.Context, ident identity.IdentityContext, cv repositories.NewCv) (*models.Cv, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	m.last = cv
	now := time.Now()
	created := models.Cv{ID: uuid.New(), JobID: cv.JobID, Status: models.StatusQueued, CreatedAt: now, UpdatedAt: now,
		JobTitle: cv.JobTitle, Company: cv.Company, FileName: cv.FileName}
	m.cvs[ownerKey(ident)] = append([]models.Cv{created}, m.cvs[ownerKey(ident)]...)
	m.sources[created.ID] = cv
	return &created, nil
}

func (m *memoryCvs) Get(_ context.Context, ident identity.IdentityContext, id uuid.UUID) (*models.Cv, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	for _, cv := range m.cvs[ownerKey(ident)] {
		if cv.ID == id {
			return &cv, nil
		}
	}
	return nil, nil
}

func (m *memoryCvs) List(_ context.Context, ident identity.IdentityContext, jobID *uuid.UUID) ([]models.Cv, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	items := []models.Cv{}
	for _, cv := range m.cvs[ownerKey(ident)] {
		if jobID == nil || cv.JobID == *jobID {
			items = append(items, cv)
		}
	}
	return items, nil
}

func (m *memoryCvs) Summaries(ctx context.Context, ident identity.IdentityContext, jobID *uuid.UUID) ([]models.CvSummary, error) {
	full, err := m.List(ctx, ident, jobID)
	if err != nil {
		return nil, err
	}
	items := []models.CvSummary{}
	for _, cv := range full {
		items = append(items, models.CvSummary{ID: cv.ID, JobID: cv.JobID, Status: cv.Status, CreatedAt: cv.CreatedAt,
			UpdatedAt: cv.UpdatedAt, JobTitle: cv.JobTitle, Company: cv.Company})
	}
	return items, nil
}

func (m *memoryCvs) Source(_ context.Context, ident identity.IdentityContext, id uuid.UUID) (*repositories.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, cv := range m.cvs[ownerKey(ident)] {
		if source, ok := m.sources[id]; ok && cv.ID == id {
			task := &repositories.Task{ID: id, Request: source.Request, CreatedAt: cv.CreatedAt}
			if err := json.Unmarshal(source.ProfileSnapshot, &task.Profile); err != nil {
				return nil, err
			}
			if err := json.Unmarshal(source.JobSnapshot, &task.Job); err != nil {
				return nil, err
			}
			return task, nil
		}
	}
	return nil, nil
}

func (m *memoryCvs) SaveTailored(_ context.Context, ident identity.IdentityContext, id uuid.UUID, tailored models.CvDocument, ats models.Ats) (*models.Cv, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.cvs[ownerKey(ident)]
	for i := range list {
		if list[i].ID == id && list[i].Status == models.StatusReady {
			at := time.Now()
			list[i].Tailored, list[i].Ats, list[i].EditedAt = &tailored, &ats, &at
			saved := list[i]
			return &saved, nil
		}
	}
	return nil, nil
}

func (m *memoryCvs) Delete(_ context.Context, ident identity.IdentityContext, id uuid.UUID) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return false, m.fail
	}
	list := m.cvs[ownerKey(ident)]
	kept := slices.DeleteFunc(slices.Clone(list), func(cv models.Cv) bool { return cv.ID == id })
	m.cvs[ownerKey(ident)] = kept
	return len(kept) < len(list), nil
}

// fakeSources serves the sample profile and the seed jobs.
type fakeSources struct {
	profile    models.Profile
	jobs       map[uuid.UUID]models.Job
	profileErr error
	jobErr     error
	photo      []byte
	// similarity is what RoleSimilarity answers, and similarityAsked the roles it was asked about.
	similarity      *float64
	similarityAsked [][]string
}

func newFakeSources(t *testing.T) *fakeSources {
	job := catalogJob(t, 0)
	return &fakeSources{profile: sampleProfile(t), jobs: map[uuid.UUID]models.Job{job.ID: job}}
}

func (f *fakeSources) Profile(context.Context) (models.Profile, json.RawMessage, error) {
	if f.profileErr != nil {
		return models.Profile{}, nil, f.profileErr
	}
	raw, _ := json.Marshal(f.profile)
	return f.profile, raw, nil
}

func (f *fakeSources) Photo(context.Context) ([]byte, string, error) {
	if f.profileErr != nil {
		return nil, "", f.profileErr
	}
	if f.photo == nil {
		return nil, "", nil
	}
	return f.photo, "image/png", nil
}

func (f *fakeSources) RoleSimilarity(_ context.Context, id uuid.UUID, roles []string) *float64 {
	f.similarityAsked = append(f.similarityAsked, roles)
	return f.similarity
}

func (f *fakeSources) Job(_ context.Context, id uuid.UUID) (models.Job, json.RawMessage, error) {
	if f.jobErr != nil {
		return models.Job{}, nil, f.jobErr
	}
	job, ok := f.jobs[id]
	if !ok {
		return job, nil, apperrors.NewNotFound("Job", id.String())
	}
	raw, _ := json.Marshal(job)
	return job, raw, nil
}

type cvHarness struct {
	repo    *memoryCvs
	sources *fakeSources
	printer *fakePrinter
	queued  int
}

// fakePrinter plays Gotenberg.
type fakePrinter struct {
	page string
	err  error
}

func (p *fakePrinter) PDF(_ context.Context, page string) ([]byte, error) {
	p.page = page
	return []byte("%PDF-fake"), p.err
}

// ready marks the caller's CV ready with the sample profile's documents.
func (m *memoryCvs) ready(t *testing.T, id string) {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	written := cvdoc.Write(sampleProfile(t), engineJob(t, 0), request(), now)
	for owner, list := range m.cvs {
		for i := range list {
			if list[i].ID.String() == id {
				list[i].Status = models.StatusReady
				list[i].Tailored, list[i].Profile, list[i].Ats = &written.Tailored, &written.Profile, &written.Ats
			}
		}
		m.cvs[owner] = list
	}
}

func (h *cvHarness) handler(ident *identity.IdentityContext) http.Handler {
	router := chi.NewRouter()
	routes.Register(router, routes.Deps{DB: okPinger{}, Cvs: services.NewCvService(h.repo, h.sources, h.printer, func() { h.queued++ }), Writer: writer.New(nil)})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ident != nil {
			r = r.WithContext(identity.WithContext(r.Context(), *ident))
		}
		router.ServeHTTP(w, r)
	})
}

func newCvHarness(t *testing.T) (*cvHarness, http.Handler) {
	h := &cvHarness{repo: newMemoryCvs(), sources: newFakeSources(t), printer: &fakePrinter{}}
	dev := identity.Dev()
	return h, h.handler(&dev)
}

func errorField(body map[string]any) any {
	envelope, _ := body["error"].(map[string]any)
	details, _ := envelope["context"].(map[string]any)
	return details["field"]
}

func TestQuestionsThroughRoutes(t *testing.T) {
	_, handler := newCvHarness(t)
	status, body := testutil.Do(t, handler, http.MethodGet, "/api/v1/jobs/"+jobID+"/questions", nil)
	score := cvdoc.Questions(cvdoc.ReadJob(catalogJob(t, 0)), sampleProfile(t), time.Now()).BaseScore
	if status != http.StatusOK || body["job_id"] != jobID || body["base_score"] != float64(score) {
		t.Fatalf("questions: %d %v", status, body)
	}
	if gaps := body["gaps"].([]any); len(gaps) != 4 || gaps[0].(map[string]any)["skill"] != "Snowflake" {
		t.Fatalf("gaps: %v", gaps)
	}
	if status, body := testutil.Do(t, handler, http.MethodGet, "/api/v1/jobs/"+uuid.NewString()+"/questions", nil); status != http.StatusNotFound ||
		testutil.ErrorCode(body) != "NOT_FOUND" {
		t.Fatalf("unknown job: %d %v", status, body)
	}
}

func TestQuestionsCountHowCloseTheAdReadsToTheTargetRoles(t *testing.T) {
	h, handler := newCvHarness(t)
	profile := sampleProfile(t)
	profile.TargetRoles = []string{"DevOps Engineer", "SRE"}
	h.sources.profile = profile
	base := func(similarity *float64) float64 {
		job := catalogJob(t, 0)
		job.RoleSimilarity = similarity
		return float64(cvdoc.Questions(cvdoc.ReadJob(job), profile, time.Now()).BaseScore)
	}

	// The jobs service knows: the score is the one Find jobs shows with it.
	close, far := 0.95, 0.3
	for _, similarity := range []*float64{&close, &far, nil} {
		h.sources.similarity = similarity
		status, body := testutil.Do(t, handler, http.MethodGet, "/api/v1/jobs/"+jobID+"/questions", nil)
		if status != http.StatusOK || body["base_score"] != base(similarity) {
			t.Fatalf("similarity %v: %d %v, want %v", similarity, status, body["base_score"], base(similarity))
		}
	}
	if base(&close) <= base(&far) {
		t.Fatalf("the score of an ad close to the roles is higher: %v and %v", base(&close), base(&far))
	}
	equal(t, h.sources.similarityAsked, [][]string{{"DevOps Engineer", "SRE"}, {"DevOps Engineer", "SRE"}, {"DevOps Engineer", "SRE"}})
}

func TestCvsThroughRoutes(t *testing.T) {
	h, handler := newCvHarness(t)
	if status, list := testutil.Do(t, handler, http.MethodGet, cvsPath, nil); status != http.StatusOK || fmt.Sprint(list["items"]) != "[]" {
		t.Fatalf("empty list: %d %v", status, list)
	}
	status, cv := testutil.Do(t, handler, http.MethodPost, cvsPath, map[string]any{"job_id": " " + jobID + " ", "focus": []string{"SQL"}})
	if status != http.StatusAccepted || cv["status"] != "queued" || cv["file_name"] != "Andrei_Popescu_CV_Capgemini_Romania.pdf" ||
		cv["job_title"] != "Snowflake Administrator DevOps" || cv["company"] != "Capgemini Romania" || cv["tailored"] != nil {
		t.Fatalf("create: %d %v", status, cv)
	}
	if h.queued != 1 {
		t.Fatalf("the worker is woken once: %d", h.queued)
	}
	request := h.repo.last.Request
	if request.JobID != jobID || request.SkipRoles == nil || request.Confirmed == nil || len(request.Focus) != 1 {
		t.Fatalf("the request is stored clean: %+v", request)
	}
	var snapshot models.Profile
	if err := json.Unmarshal(h.repo.last.ProfileSnapshot, &snapshot); err != nil || snapshot.Name != "Andrei Popescu" {
		t.Fatalf("profile snapshot: %v %v", snapshot.Name, err)
	}
	id := cv["id"].(string)
	if status, got := testutil.Do(t, handler, http.MethodGet, cvsPath+"/"+id, nil); status != http.StatusOK || got["id"] != id {
		t.Fatalf("get: %d %v", status, got)
	}
	for _, query := range []string{"", "?job_id=" + jobID} {
		if _, list := testutil.Do(t, handler, http.MethodGet, cvsPath+query, nil); len(list["items"].([]any)) != 1 {
			t.Fatalf("list %q: %v", query, list)
		}
	}
	if _, list := testutil.Do(t, handler, http.MethodGet, cvsPath+"?job_id="+uuid.NewString(), nil); fmt.Sprint(list["items"]) != "[]" {
		t.Fatalf("another job's CVs: %v", list)
	}

	other := identity.New(uuid.New(), uuid.NewString())
	stranger := h.handler(&other)
	if status, _ := testutil.Do(t, stranger, http.MethodGet, cvsPath+"/"+id, nil); status != http.StatusNotFound {
		t.Fatalf("another person cannot read it: %d", status)
	}
	if status, _ := testutil.Do(t, stranger, http.MethodDelete, cvsPath+"/"+id, nil); status != http.StatusNotFound {
		t.Fatalf("another person cannot delete it: %d", status)
	}
	if status, _ := testutil.Do(t, handler, http.MethodDelete, cvsPath+"/"+id, nil); status != http.StatusNoContent {
		t.Fatalf("delete: %d", status)
	}
	if status, body := testutil.Do(t, handler, http.MethodGet, cvsPath+"/"+id, nil); status != http.StatusNotFound || testutil.ErrorCode(body) != "NOT_FOUND" {
		t.Fatalf("get deleted: %d %v", status, body)
	}
}

func TestCvSummariesThroughRoutes(t *testing.T) {
	h, handler := newCvHarness(t)
	status, cv := testutil.Do(t, handler, http.MethodPost, cvsPath, map[string]any{"job_id": jobID})
	if status != http.StatusAccepted {
		t.Fatalf("create: %d %v", status, cv)
	}
	h.repo.ready(t, cv["id"].(string))
	for _, query := range []string{"?view=summary", "?view=summary&job_id=" + jobID} {
		status, list := testutil.Do(t, handler, http.MethodGet, cvsPath+query, nil)
		items, _ := list["items"].([]any)
		if status != http.StatusOK || len(items) != 1 {
			t.Fatalf("summaries %q: %d %v", query, status, list)
		}
		item := items[0].(map[string]any)
		keys := slices.Sorted(maps.Keys(item))
		equal(t, keys, []string{"company", "created_at", "id", "job_id", "job_title", "status", "updated_at"})
		equal(t, item["id"], cv["id"])
		equal(t, item["status"], "ready")
		equal(t, item["job_title"], "Snowflake Administrator DevOps")
		equal(t, item["company"], "Capgemini Romania")
		equal(t, item["created_at"], cv["created_at"])
	}
	if _, list := testutil.Do(t, handler, http.MethodGet, cvsPath+"?view=summary&job_id="+uuid.NewString(), nil); fmt.Sprint(list["items"]) != "[]" {
		t.Fatalf("another job's summaries: %v", list)
	}
	if _, list := testutil.Do(t, handler, http.MethodGet, cvsPath, nil); list["items"].([]any)[0].(map[string]any)["tailored"] == nil {
		t.Fatalf("without a view the list is whole: %v", list)
	}
	for _, query := range []string{"?view=full", "?view=SUMMARY", "?view=summary&job_id=nope"} {
		status, body := testutil.Do(t, handler, http.MethodGet, cvsPath+query, nil)
		if status != http.StatusUnprocessableEntity || testutil.ErrorCode(body) != "VALIDATION_FAILED" {
			t.Fatalf("%q: %d %v", query, status, body)
		}
	}
	_, body := testutil.Do(t, handler, http.MethodGet, cvsPath+"?view=full", nil)
	equal(t, errorField(body), "view")
}

func TestWriterStatusThroughRoutes(t *testing.T) {
	_, handler := newCvHarness(t)
	status, body := testutil.Do(t, handler, http.MethodGet, "/api/v1/writer", nil)
	if status != http.StatusOK || body["writer"] != "rules" || body["state"] != "off" {
		t.Fatalf("writer: %d %v", status, body)
	}
}

func TestCvFilesThroughRoutes(t *testing.T) {
	h, handler := newCvHarness(t)
	_, cv := testutil.Do(t, handler, http.MethodPost, cvsPath, map[string]any{"job_id": jobID})
	file := cvsPath + "/" + cv["id"].(string) + "/file"
	if status, body := testutil.Do(t, handler, http.MethodGet, file+"?format=pdf", nil); status != http.StatusConflict || testutil.ErrorCode(body) != "CONSTRAINT_VIOLATION" {
		t.Fatalf("not ready: %d %v", status, body)
	}
	h.repo.ready(t, cv["id"].(string))
	for _, tc := range []struct{ query, contentType, name, prefix string }{
		{"?format=pdf", "application/pdf", "Andrei_Popescu_CV_Capgemini_Romania.pdf", "%PDF"},
		{"?format=pdf&version=profile", "application/pdf", "Andrei_Popescu_CV_Capgemini_Romania.pdf", "%PDF"},
		{"?format=docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "Andrei_Popescu_CV_Capgemini_Romania.docx", "PK"},
	} {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, file+tc.query, nil))
		if res.Code != http.StatusOK || res.Header().Get("Content-Type") != tc.contentType ||
			res.Header().Get("Content-Disposition") != `attachment; filename=`+tc.name || !strings.HasPrefix(res.Body.String(), tc.prefix) {
			t.Fatalf("%s: %d %v %q", tc.query, res.Code, res.Header(), res.Body.String()[:min(20, res.Body.Len())])
		}
	}
	if !strings.Contains(h.printer.page, "<h2>Summary</h2>") {
		t.Fatalf("the printer gets the page: %q", h.printer.page)
	}
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, file+"?format=pdf&template=elegant", nil))
	if !strings.Contains(h.printer.page, "Caladea") {
		t.Fatal("the printer gets the chosen template")
	}
	for _, tc := range []struct{ query, field string }{{"?format=txt", "format"}, {"", "format"}, {"?format=pdf&version=draft", "version"}, {"?format=docx&template=fancy", "template"}} {
		if status, body := testutil.Do(t, handler, http.MethodGet, file+tc.query, nil); status != http.StatusUnprocessableEntity || errorField(body) != tc.field {
			t.Fatalf("%q: %d %v", tc.query, status, body)
		}
	}
	if status, _ := testutil.Do(t, handler, http.MethodGet, cvsPath+"/"+uuid.NewString()+"/file?format=pdf", nil); status != http.StatusNotFound {
		t.Fatalf("unknown CV: %d", status)
	}
	h.printer.err = apperrors.NewDependencyUnavailable("gotenberg")
	if status, _ := testutil.Do(t, handler, http.MethodGet, file+"?format=pdf", nil); status != http.StatusServiceUnavailable {
		t.Fatalf("no Gotenberg: %d", status)
	}
}

func TestCvRequestValidation(t *testing.T) {
	h, handler := newCvHarness(t)
	for _, tc := range []struct {
		method, path string
		payload      any
		field        any
	}{
		{http.MethodPost, cvsPath, map[string]any{"job_id": "nope"}, "job_id"},
		{http.MethodPost, cvsPath, map[string]any{}, "job_id"},
		{http.MethodPost, cvsPath, map[string]any{"job_id": jobID, "focus": []string{"a", "b", "c", "d"}}, "focus"},
		{http.MethodPost, cvsPath, map[string]any{"job_id": jobID, "language": "fr"}, "language"},
		{http.MethodPost, cvsPath, map[string]any{"job_id": jobID, "confirmed": []int{-1}}, "confirmed"},
		{http.MethodPost, cvsPath, map[string]any{"job_id": jobID, "confirmed": "one"}, nil},
		{http.MethodPost, cvsPath, "{", nil},
		{http.MethodGet, cvsPath + "?job_id=nope", nil, "job_id"},
		{http.MethodGet, cvsPath + "/nope", nil, "id"},
		{http.MethodDelete, cvsPath + "/nope", nil, "id"},
		{http.MethodGet, "/api/v1/jobs/nope/questions", nil, "job_id"},
	} {
		status, body := testutil.Do(t, handler, tc.method, tc.path, tc.payload)
		if status != http.StatusUnprocessableEntity || testutil.ErrorCode(body) != "VALIDATION_FAILED" || errorField(body) != tc.field {
			t.Errorf("%s %s %v: %d %v", tc.method, tc.path, tc.payload, status, body)
		}
	}
	if h.queued != 0 {
		t.Fatalf("nothing invalid is queued: %d", h.queued)
	}
}

func TestCvSourcesFailures(t *testing.T) {
	h, handler := newCvHarness(t)
	if status, _ := testutil.Do(t, handler, http.MethodPost, cvsPath, map[string]any{"job_id": uuid.NewString()}); status != http.StatusNotFound {
		t.Fatalf("unknown job: %d", status)
	}
	h.sources.profileErr = apperrors.NewDependencyUnavailable("profile")
	for _, tc := range []struct{ method, path string }{{http.MethodPost, cvsPath}, {http.MethodGet, "/api/v1/jobs/" + jobID + "/questions"}} {
		status, body := testutil.Do(t, handler, tc.method, tc.path, map[string]any{"job_id": jobID})
		if status != http.StatusServiceUnavailable || testutil.ErrorCode(body) != "DEPENDENCY_UNAVAILABLE" {
			t.Fatalf("%s without profile: %d %v", tc.path, status, body)
		}
	}
	h.sources.jobErr = apperrors.NewDependencyUnavailable("jobs")
	if status, _ := testutil.Do(t, handler, http.MethodGet, "/api/v1/jobs/"+jobID+"/questions", nil); status != http.StatusServiceUnavailable {
		t.Fatalf("without jobs: %d", status)
	}
	if h.queued != 0 {
		t.Fatalf("nothing is queued: %d", h.queued)
	}
}

func everyCvRoute() []struct {
	method, path string
	payload      any
} {
	id := uuid.NewString()
	return []struct {
		method, path string
		payload      any
	}{
		{http.MethodGet, "/api/v1/jobs/" + jobID + "/questions", nil},
		{http.MethodGet, cvsPath, nil},
		{http.MethodPost, cvsPath, map[string]any{"job_id": jobID}},
		{http.MethodGet, cvsPath + "/" + id, nil},
		{http.MethodGet, cvsPath + "/" + id + "/profile-entries", nil},
		{http.MethodDelete, cvsPath + "/" + id, nil},
	}
}

func TestCvsRequireAnIdentity(t *testing.T) {
	h, _ := newCvHarness(t)
	handler := h.handler(nil)
	for _, tc := range everyCvRoute() {
		if status, body := testutil.Do(t, handler, tc.method, tc.path, tc.payload); status != http.StatusUnauthorized || testutil.ErrorCode(body) != "AUTH_REQUIRED" {
			t.Errorf("%s %s without identity: %d %v", tc.method, tc.path, status, body)
		}
	}
}

func TestCvRepositoryFailuresSurface(t *testing.T) {
	h, handler := newCvHarness(t)
	h.repo.fail = apperrors.New(apperrors.DatabaseUnavailable, "down")
	for _, tc := range everyCvRoute()[1:] {
		if status, body := testutil.Do(t, handler, tc.method, tc.path, tc.payload); status != http.StatusServiceUnavailable {
			t.Errorf("%s %s: %d %v", tc.method, tc.path, status, body)
		}
	}
}

// memoryProbes is an in-memory Probes store.
type memoryProbes struct {
	mu    sync.Mutex
	kept  map[string]repositories.StoredProbe
	saves int
}

func (m *memoryProbes) Probe(_ context.Context, ident identity.IdentityContext, jobID uuid.UUID) (*repositories.StoredProbe, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if probe, ok := m.kept[ownerKey(ident)+jobID.String()]; ok {
		return &probe, nil
	}
	return nil, nil
}

func (m *memoryProbes) SaveProbe(_ context.Context, ident identity.IdentityContext, jobID uuid.UUID, probe repositories.StoredProbe) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.saves++
	probe.UpdatedAt = time.Now()
	m.kept[ownerKey(ident)+jobID.String()] = probe
	return nil
}

// fakeProber answers with its questions, or fails.
type fakeProber struct {
	mu           sync.Mutex
	calls        int
	profileCalls int
	analyzed     int
	fail         bool
	available    bool
	release      chan struct{}
}

func (f *fakeProber) Questions(context.Context, models.Job, models.Profile) ([]models.ProbeQuestion, error) {
	if f.release != nil {
		<-f.release
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.fail {
		return nil, errors.New("no")
	}
	return []models.ProbeQuestion{{Theme: "CI/CD", Question: "How many services?", Place: "experience:r1"}}, nil
}

func (f *fakeProber) ProfileQuestions(context.Context, models.Profile) ([]models.ProbeQuestion, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.profileCalls++
	if f.fail {
		return nil, errors.New("no")
	}
	return []models.ProbeQuestion{{Theme: "Infrastructure", Question: "How many accounts?", Place: "experience:r1", Choices: []string{"Under 5 accounts"}}}, nil
}

func (f *fakeProber) Analyze(context.Context, models.Job) error {
	if f.release != nil {
		<-f.release
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.analyzed++
	if f.fail {
		return errors.New("no")
	}
	return nil
}

func (f *fakeProber) Available() bool { return f.available }

func TestAnalysisStartsInTheBackground(t *testing.T) {
	h := &cvHarness{repo: newMemoryCvs(), sources: newFakeSources(t), printer: &fakePrinter{}}
	prober := &fakeProber{available: true, release: make(chan struct{})}
	service := services.NewCvService(h.repo, h.sources, h.printer, func() {}).WithProbes(&memoryProbes{kept: map[string]repositories.StoredProbe{}}, prober)
	router := chi.NewRouter()
	routes.Register(router, routes.Deps{DB: okPinger{}, Cvs: service, Writer: writer.New(nil)})
	dev := identity.Dev()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		router.ServeHTTP(w, r.WithContext(identity.WithContext(r.Context(), dev)))
	})
	path := "/api/v1/jobs/" + jobID + "/analysis"
	for range 2 {
		if status, body := testutil.Do(t, handler, http.MethodPost, path, nil); status != http.StatusAccepted || body["status"] != "pending" {
			t.Fatalf("started: %d %v", status, body)
		}
	}
	close(prober.release)
	deadline := time.Now().Add(5 * time.Second)
	for {
		prober.mu.Lock()
		analyzed := prober.analyzed
		prober.mu.Unlock()
		if analyzed == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the analysis never ran")
		}
		time.Sleep(10 * time.Millisecond)
	}
	prober.available = false
	if _, body := testutil.Do(t, handler, http.MethodPost, path, nil); body["status"] != "unavailable" {
		t.Fatalf("Claude unavailable: %v", body)
	}
	if status, _ := testutil.Do(t, handler, http.MethodPost, "/api/v1/jobs/"+uuid.NewString()+"/analysis", nil); status != http.StatusNotFound {
		t.Fatalf("unknown job: %d", status)
	}
	if status, _ := testutil.Do(t, handler, http.MethodPost, "/api/v1/jobs/nope/analysis", nil); status != http.StatusUnprocessableEntity {
		t.Fatalf("bad id: %d", status)
	}
	_, plain := newCvHarness(t)
	if _, body := testutil.Do(t, plain, http.MethodPost, path, nil); body["status"] != "unavailable" {
		t.Fatalf("no prober: %v", body)
	}
}

func TestProbeIsAskedInTheBackgroundAndKeptForTheFacts(t *testing.T) {
	h := &cvHarness{repo: newMemoryCvs(), sources: newFakeSources(t), printer: &fakePrinter{}}
	store := &memoryProbes{kept: map[string]repositories.StoredProbe{}}
	prober := &fakeProber{available: true, release: make(chan struct{})}
	service := services.NewCvService(h.repo, h.sources, h.printer, func() {}).WithProbes(store, prober)
	settled := make(chan struct{}, 4)
	service.OnProbeSettled(func() { settled <- struct{}{} })
	router := chi.NewRouter()
	routes.Register(router, routes.Deps{DB: okPinger{}, Cvs: service, Writer: writer.New(nil)})
	dev := identity.Dev()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		router.ServeHTTP(w, r.WithContext(identity.WithContext(r.Context(), dev)))
	})
	path := "/api/v1/jobs/" + jobID + "/probe"

	for range 2 {
		if status, body := testutil.Do(t, handler, http.MethodGet, path, nil); status != http.StatusOK || body["status"] != "pending" {
			t.Fatalf("pending while asked: %d %v", status, body)
		}
		// While they are asked, a poll reads neither the job nor the profile.
		h.sources.jobErr, h.sources.profileErr = errors.New("jobs down"), errors.New("profile down")
	}
	h.sources.jobErr, h.sources.profileErr = nil, nil
	close(prober.release)
	<-settled
	status, body := testutil.Do(t, handler, http.MethodGet, path, nil)
	if status != http.StatusOK || body["status"] != "ready" || len(body["questions"].([]any)) != 1 {
		t.Fatalf("ready: %d %v", status, body)
	}
	equal(t, prober.calls, 1)

	h.sources.profile.Experience[0].Notes = []models.Note{{Text: "Used by 40 services"}}
	if _, body := testutil.Do(t, handler, http.MethodGet, path, nil); body["status"] != "pending" {
		t.Fatalf("new facts are asked about again: %v", body)
	}
	<-settled
	equal(t, prober.calls, 2)

	prober.fail = true
	h.sources.profile.Experience[0].Notes = nil
	testutil.Do(t, handler, http.MethodGet, path, nil)
	<-settled
	if _, body := testutil.Do(t, handler, http.MethodGet, path, nil); body["status"] != "unavailable" {
		t.Fatalf("a failure is unavailable for a while: %v", body)
	}
	equal(t, prober.calls, 3)

	prober.available = false
	h.sources.profile.Skills = append(h.sources.profile.Skills, "Go")
	if _, body := testutil.Do(t, handler, http.MethodGet, path, nil); body["status"] != "unavailable" {
		t.Fatalf("Claude unavailable: %v", body)
	}
	if status, _ := testutil.Do(t, handler, http.MethodGet, "/api/v1/jobs/"+uuid.NewString()+"/probe", nil); status != http.StatusNotFound {
		t.Fatalf("unknown job: %d", status)
	}
	if status, _ := testutil.Do(t, handler, http.MethodGet, "/api/v1/jobs/nope/probe", nil); status != http.StatusUnprocessableEntity {
		t.Fatalf("bad id: %d", status)
	}
}

func TestProbeIsUnavailableWithoutAProber(t *testing.T) {
	_, handler := newCvHarness(t)
	if _, body := testutil.Do(t, handler, http.MethodGet, "/api/v1/jobs/"+jobID+"/probe", nil); body["status"] != "unavailable" {
		t.Fatalf("no prober: %v", body)
	}
}

func TestProfileProbeIsAskedOnceForEveryJob(t *testing.T) {
	h := &cvHarness{repo: newMemoryCvs(), sources: newFakeSources(t), printer: &fakePrinter{}}
	store := &memoryProbes{kept: map[string]repositories.StoredProbe{}}
	prober := &fakeProber{available: true}
	service := services.NewCvService(h.repo, h.sources, h.printer, func() {}).WithProbes(store, prober)
	settled := make(chan struct{}, 4)
	service.OnProbeSettled(func() { settled <- struct{}{} })
	router := chi.NewRouter()
	routes.Register(router, routes.Deps{DB: okPinger{}, Cvs: service, Writer: writer.New(nil)})
	dev := identity.Dev()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		router.ServeHTTP(w, r.WithContext(identity.WithContext(r.Context(), dev)))
	})
	if _, body := testutil.Do(t, handler, http.MethodGet, "/api/v1/probe", nil); body["status"] != "pending" {
		t.Fatalf("pending: %v", body)
	}
	<-settled
	status, body := testutil.Do(t, handler, http.MethodGet, "/api/v1/probe", nil)
	question := body["questions"].([]any)[0].(map[string]any)
	if status != http.StatusOK || body["status"] != "ready" || question["choices"].([]any)[0] != "Under 5 accounts" {
		t.Fatalf("ready: %d %v", status, body)
	}
	equal(t, prober.profileCalls, 1)
	equal(t, prober.calls, 0)
	// The questions kept in English are asked again once the person uses the app in Romanian.
	h.sources.profile.AppLanguage = "ro"
	if _, body := testutil.Do(t, handler, http.MethodGet, "/api/v1/probe", nil); body["status"] != "pending" {
		t.Fatalf("asked again in Romanian: %v", body)
	}
	<-settled
	equal(t, prober.profileCalls, 2)
	if _, body := testutil.Do(t, handler, http.MethodGet, "/api/v1/probe", nil); body["status"] != "ready" {
		t.Fatalf("kept in Romanian: %v", body)
	}
	equal(t, prober.profileCalls, 2)
	h.sources.profileErr = apperrors.NewDependencyUnavailable("profile")
	if status, _ := testutil.Do(t, handler, http.MethodGet, "/api/v1/probe", nil); status != http.StatusServiceUnavailable {
		t.Fatalf("no profile: %d", status)
	}
	_, plain := newCvHarness(t)
	if _, body := testutil.Do(t, plain, http.MethodGet, "/api/v1/probe", nil); body["status"] != "unavailable" {
		t.Fatalf("no prober: %v", body)
	}
}

func TestEditingATailoredCvThroughRoutes(t *testing.T) {
	h, handler := newCvHarness(t)
	_, cv := testutil.Do(t, handler, http.MethodPost, cvsPath, map[string]any{"job_id": jobID})
	id := cv["id"].(string)
	tailored := cvsPath + "/" + id + "/tailored"
	edit := map[string]any{"headline": "Platform engineer", "summary": " Runs Kubernetes for a data team. ", "skills": []string{"Kubernetes", " ", "SQL"},
		"experience": [][]string{{"Wrote the Terraform modules every team uses.", ""}, {"Kept the office servers patched."}}, "projects": [][]string{{"Runs a home lab."}},
		"additional": []string{}}
	if status, body := testutil.Do(t, handler, http.MethodPut, tailored, edit); status != http.StatusConflict || testutil.ErrorCode(body) != "CONSTRAINT_VIOLATION" {
		t.Fatalf("not ready: %d %v", status, body)
	}
	h.repo.ready(t, id)
	_, before := testutil.Do(t, handler, http.MethodGet, cvsPath+"/"+id, nil)
	roles := len(before["tailored"].(map[string]any)["experience"].([]any))
	projects := len(before["tailored"].(map[string]any)["projects"].([]any))
	experience := [][]string{{"Wrote the Terraform modules every team uses.", ""}}
	for len(experience) < roles {
		experience = append(experience, []string{"Kept the office servers patched."})
	}
	project := [][]string{}
	for len(project) < projects {
		project = append(project, []string{"Runs a home lab."})
	}
	edit["experience"], edit["projects"] = experience, project
	status, saved := testutil.Do(t, handler, http.MethodPut, tailored, edit)
	if status != http.StatusOK || saved["edited_at"] == nil {
		t.Fatalf("edit: %d %v", status, saved)
	}
	document := saved["tailored"].(map[string]any)
	if document["summary"] != "Runs Kubernetes for a data team." || document["headline"] != "Platform engineer" ||
		fmt.Sprint(document["skills"]) != "[Kubernetes SQL]" || document["name"] != before["tailored"].(map[string]any)["name"] {
		t.Fatalf("document: %v", document)
	}
	first := document["experience"].([]any)[0].(map[string]any)
	if fmt.Sprint(first["bullets"]) != "[Wrote the Terraform modules every team uses.]" || first["role"] != before["tailored"].(map[string]any)["experience"].([]any)[0].(map[string]any)["role"] {
		t.Fatalf("role: %v", first)
	}
	if saved["ats"] == nil {
		t.Fatal("the ATS check is made again")
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, cvsPath+"/"+id+"/file?format=pdf", nil))
	if res.Code != http.StatusOK || !strings.Contains(h.printer.page, "Runs Kubernetes for a data team.") {
		t.Fatalf("the file has the edit: %d", res.Code)
	}

	for _, tc := range []struct {
		change func(map[string]any)
		field  string
	}{
		{func(e map[string]any) { e["experience"] = [][]string{} }, "experience"},
		{func(e map[string]any) { e["summary"] = strings.Repeat("a", 1201) }, "summary"},
		{func(e map[string]any) {
			e["skills"] = make([]string, 0, 41)
			for i := 0; i < 41; i++ {
				e["skills"] = append(e["skills"].([]string), fmt.Sprint("s", i))
			}
		}, "skills"},
	} {
		bad := map[string]any{}
		for k, v := range edit {
			bad[k] = v
		}
		tc.change(bad)
		if status, body := testutil.Do(t, handler, http.MethodPut, tailored, bad); status != http.StatusUnprocessableEntity || errorField(body) != tc.field {
			t.Fatalf("%s: %d %v", tc.field, status, body)
		}
	}
	other := identity.New(uuid.New(), uuid.NewString())
	if status, _ := testutil.Do(t, h.handler(&other), http.MethodPut, tailored, edit); status != http.StatusNotFound {
		t.Fatalf("another person cannot edit it: %d", status)
	}

	order := []int{}
	for i := roles - 1; i >= 0; i-- {
		order = append(order, i)
	}
	edit["sections"], edit["experience_order"] = []string{"experience", "summary"}, order
	status, moved := testutil.Do(t, handler, http.MethodPut, tailored, edit)
	if status != http.StatusOK {
		t.Fatalf("reorder: %d %v", status, moved)
	}
	sections := moved["tailored"].(map[string]any)["sections"].([]any)
	if fmt.Sprint(sections[:3]) != "[experience summary skills]" || len(sections) != 8 {
		t.Fatalf("sections: %v", sections)
	}
	movedRoles := moved["tailored"].(map[string]any)["experience"].([]any)
	if roles > 1 && fmt.Sprint(movedRoles[roles-1].(map[string]any)["bullets"]) != "[Wrote the Terraform modules every team uses.]" {
		t.Fatalf("the first role moved last: %v", movedRoles)
	}
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, cvsPath+"/"+id+"/file?format=pdf", nil))
	if res.Code != http.StatusOK || strings.Index(h.printer.page, "<h2>Experience</h2>") > strings.Index(h.printer.page, "<h2>Summary</h2>") {
		t.Fatalf("the file follows the order: %d", res.Code)
	}
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, cvsPath+"/"+id+"/file?format=docx", nil))
	if res.Code != http.StatusOK {
		t.Fatalf("docx: %d", res.Code)
	}
	for _, tc := range []struct {
		key   string
		value any
	}{{"sections", []string{"summary", "summary"}}, {"sections", []string{"photos"}}, {"experience_order", []int{0, 0, 5}}} {
		bad := map[string]any{}
		for k, v := range edit {
			bad[k] = v
		}
		bad[tc.key] = tc.value
		if status, body := testutil.Do(t, handler, http.MethodPut, tailored, bad); status != http.StatusUnprocessableEntity || errorField(body) != tc.key {
			t.Fatalf("%s %v: %d %v", tc.key, tc.value, status, body)
		}
	}
}

func TestACvShowsThePhotoOnlyWhenThePersonTurnsItOn(t *testing.T) {
	h, handler := newCvHarness(t)
	_, cv := testutil.Do(t, handler, http.MethodPost, cvsPath, map[string]any{"job_id": jobID})
	id := cv["id"].(string)
	h.repo.ready(t, id)
	h.sources.photo = []byte("\x89PNG\r\n\x1a\nphoto")
	file := func(format string) *httptest.ResponseRecorder {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, cvsPath+"/"+id+"/file?format="+format, nil))
		return res
	}
	if res := file("pdf"); res.Code != http.StatusOK || strings.Contains(h.printer.page, "data:image/png") {
		t.Fatalf("no photo until it is turned on: %d", res.Code)
	}
	_, before := testutil.Do(t, handler, http.MethodGet, cvsPath+"/"+id, nil)
	document := before["tailored"].(map[string]any)
	edit := map[string]any{"headline": document["headline"], "summary": document["summary"], "skills": document["skills"], "additional": []string{},
		"experience": bulletsOf(document["experience"]), "projects": bulletsOf(document["projects"]), "photo": true}
	if status, saved := testutil.Do(t, handler, http.MethodPut, cvsPath+"/"+id+"/tailored", edit); status != http.StatusOK || saved["tailored"].(map[string]any)["photo"] != true {
		t.Fatalf("turn the photo on: %d %v", status, saved)
	}
	if res := file("pdf"); res.Code != http.StatusOK || !strings.Contains(h.printer.page, `class="with-photo"`) ||
		!strings.Contains(h.printer.page, "data:image/png;base64,") {
		t.Fatalf("the PDF shows the photo: %d", res.Code)
	}
	res := file("docx")
	if res.Code != http.StatusOK || !strings.Contains(docxPart(t, res.Body.Bytes(), "word/document.xml"), `r:embed="rIdPhoto"`) ||
		docxPart(t, res.Body.Bytes(), "word/media/photo.png") != "\x89PNG\r\n\x1a\nphoto" ||
		!strings.Contains(docxPart(t, res.Body.Bytes(), "word/_rels/document.xml.rels"), `Target="media/photo.png"`) {
		t.Fatalf("the DOCX carries the photo: %d", res.Code)
	}
	h.sources.photo = nil
	if res := file("pdf"); res.Code != http.StatusOK || strings.Contains(h.printer.page, "data:image") {
		t.Fatalf("a removed photo is left out: %d", res.Code)
	}
	h.sources.profileErr = errors.New("down")
	if res := file("pdf"); res.Code == http.StatusOK {
		t.Fatal("an unreachable profile fails the file rather than drop the photo silently")
	}
}

// bulletsOf is the bullets of each role or project of a CV as JSON gave them.
func bulletsOf(entries any) [][]string {
	out := [][]string{}
	for _, entry := range entries.([]any) {
		bullets := []string{}
		for _, bullet := range entry.(map[string]any)["bullets"].([]any) {
			bullets = append(bullets, bullet.(string))
		}
		out = append(out, bullets)
	}
	return out
}
