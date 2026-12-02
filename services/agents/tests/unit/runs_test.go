package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	platformauth "forge.local/platform-auth-go"
	"forge.local/platform-auth-go/authtest"

	"agents/internal/apperrors"
	"agents/internal/claude"
	"agents/internal/identity"
	"agents/internal/middleware"
	"agents/internal/models"
	"agents/internal/routes"
	"agents/internal/services"
	"agents/tests/testutil"
)

const runsPath = "/api/v1/runs"

func equal(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("\n got: %#v\nwant: %#v", got, want)
	}
}

type okPinger struct{}

func (okPinger) Ping(context.Context) error { return nil }

type memoryRuns struct {
	mu   sync.Mutex
	runs []models.Run
	fail error
}

func (m *memoryRuns) Record(_ context.Context, _ identity.IdentityContext, run models.Run) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	m.runs = append(m.runs, run)
	return nil
}

func (m *memoryRuns) Recent(_ context.Context, _ identity.IdentityContext, limit int) ([]models.Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	return m.runs[:min(limit, len(m.runs))], nil
}

type fakeModel struct {
	output json.RawMessage
	err    error
	asked  []claude.Request
}

func (f *fakeModel) Run(_ context.Context, req claude.Request) (json.RawMessage, error) {
	f.asked = append(f.asked, req)
	return f.output, f.err
}

func (f *fakeModel) Model() string  { return "claude-sonnet-5-5" }
func (f *fakeModel) HasToken() bool { return f.err != claude.ErrNoToken }

// runsHandler serves the routes behind the platform-auth middleware in dev mode, with the bearer token a test passes,
// and a token maker for service clients.
func runsHandler(t *testing.T, model services.Model, repo *memoryRuns) (func(token string) http.Handler, func(subject, azp string, scopes ...string) string, *authtest.Issuer) {
	t.Helper()
	return runsHandlerFor(t, services.NewRunService(model, repo))
}

// runsHandlerFor is runsHandler for a run service the test built, with the local model for instance.
func runsHandlerFor(t *testing.T, runs *services.RunService) (func(token string) http.Handler, func(subject, azp string, scopes ...string) string, *authtest.Issuer) {
	t.Helper()
	issuer := authtest.NewIssuer()
	t.Cleanup(issuer.Close)
	jwks, _ := platformauth.NewJWKSCache(platformauth.JWKSCacheOptions{})
	_ = jwks.RegisterIssuer(issuer.URL(), issuer.JWKSURL())
	guard, err := platformauth.NewAuthGuard(platformauth.NewAuthGuardConfig(platformAuthAudience, jwks))
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	routes.Register(router, routes.Deps{DB: okPinger{}, Runs: runs})
	handler := middleware.PlatformAuth(middleware.PlatformAuthOptions{Guard: guard, DevMode: true})(router)
	as := func(token string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if token != "" {
				r.Header.Set("Authorization", "Bearer "+token)
			}
			handler.ServeHTTP(w, r)
		})
	}
	serviceToken := func(subject, azp string, scopes ...string) string {
		options := issuer.Options(platformAuthAudience, subject, platformAuthTenant)
		options.Scopes = scopes
		options.ExtraClaims = map[string]any{"azp": azp}
		return issuer.Token(options)
	}
	return as, serviceToken, issuer
}

var runInput = map[string]any{"task": "write", "system": "You write CVs.", "prompt": `{"facts":[]}`, "schema": `{"type":"object"}`}

func TestRunsAnswerTheCVServiceAndRecordEachRun(t *testing.T) {
	model, repo := &fakeModel{output: json.RawMessage(`{"summary":"x"}`)}, &memoryRuns{}
	as, serviceToken, _ := runsHandler(t, model, repo)
	cv := as(serviceToken("svc-cv", "svc-cv", "agents:read", "agents:write"))
	status, answer := testutil.Do(t, cv, http.MethodPost, runsPath, runInput)
	if status != http.StatusOK || answer["model"] != "claude-sonnet-5-5" || answer["output"].(map[string]any)["summary"] != "x" {
		t.Fatalf("run: %d %v", status, answer)
	}
	picked := map[string]any{"task": "judge", "system": "s", "prompt": "p", "schema": "{}", "model": "claude-opus-5-5", "effort": "max"}
	if status, answer := testutil.Do(t, cv, http.MethodPost, runsPath, picked); status != http.StatusOK || answer["model"] != "claude-opus-5-5" {
		t.Fatalf("picked model: %d %v", status, answer)
	}
	equal(t, model.asked, []claude.Request{{System: "You write CVs.", Prompt: `{"facts":[]}`, Schema: `{"type":"object"}`},
		{System: "s", Prompt: "p", Schema: "{}", Model: "claude-opus-5-5", Effort: "max"}})
	equal(t, len(repo.runs), 2)
	equal(t, []string{repo.runs[0].Caller, repo.runs[0].Task, repo.runs[0].Model, repo.runs[0].Outcome}, []string{"svc-cv", "write", "claude-sonnet-5-5", "ok"})
	if status, list := testutil.Do(t, cv, http.MethodGet, runsPath, nil); status != http.StatusOK || len(list["items"].([]any)) != 2 {
		t.Fatalf("list: %d %v", status, list)
	}
	if status, claudeStatus := testutil.Do(t, cv, http.MethodGet, runsPath+"/claude", nil); status != http.StatusOK || claudeStatus["has_token"] != true ||
		claudeStatus["model"] != "claude-sonnet-5-5" {
		t.Fatalf("status: %d %v", status, claudeStatus)
	}

	repo.fail = apperrors.New(apperrors.DatabaseUnavailable, "down")
	if status, _ := testutil.Do(t, cv, http.MethodPost, runsPath, runInput); status != http.StatusOK {
		t.Fatalf("a run that cannot be recorded still answers: %d", status)
	}
	if status, _ := testutil.Do(t, cv, http.MethodGet, runsPath, nil); status != http.StatusServiceUnavailable {
		t.Fatalf("list without a database: %d", status)
	}
}

func TestRunsAnswerTheJobsServiceToo(t *testing.T) {
	model := &fakeModel{output: json.RawMessage(`{}`)}
	as, serviceToken, _ := runsHandler(t, model, &memoryRuns{})
	jobs := as(serviceToken("svc-jobs", "svc-jobs", "agents:write"))
	if status, body := testutil.Do(t, jobs, http.MethodPost, runsPath, runInput); status != http.StatusOK {
		t.Fatalf("svc-jobs runs: %d %v", status, body)
	}
	if status, body := testutil.Do(t, as(serviceToken("svc-jobs", "svc-jobs", "agents:read")), http.MethodPost, runsPath, runInput); status != http.StatusForbidden {
		t.Fatalf("svc-jobs without agents:write: %d %v", status, body)
	}
}

func TestRunsRefuseEveryoneButTheCallers(t *testing.T) {
	model := &fakeModel{output: json.RawMessage(`{}`)}
	as, serviceToken, issuer := runsHandler(t, model, &memoryRuns{})
	user := issuer.Options(platformAuthAudience, platformAuthSubject, platformAuthTenant)
	user.Scopes = []string{"agents:write"}
	user.ExtraClaims = map[string]any{"azp": "hoply-web"}
	for name, handler := range map[string]http.Handler{
		"dev identity":            as(""),
		"a person":                as(issuer.Token(user)),
		"cv without agents:write": as(serviceToken("svc-cv", "svc-cv", "agents:read")),
		"cv as another client":    as(serviceToken("svc-cv", "svc-profile", "agents:write")),
		"another service":         as(serviceToken("svc-profile", "svc-profile", "agents:write")),
	} {
		if status, body := testutil.Do(t, handler, http.MethodPost, runsPath, runInput); status != http.StatusForbidden || testutil.ErrorCode(body) != "PERMISSION_DENIED" {
			t.Errorf("%s: %d %v", name, status, body)
		}
	}
	equal(t, len(model.asked), 0)
}

func TestRunsNameEachFailure(t *testing.T) {
	until := time.Date(2026, 12, 1, 4, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		err     error
		status  int
		outcome string
	}{
		{claude.ErrNoToken, http.StatusServiceUnavailable, "no_token"},
		{claude.ErrLoginNeeded, http.StatusServiceUnavailable, "login_needed"},
		{&claude.LimitError{Until: until}, http.StatusTooManyRequests, "usage_limit"},
		{errors.Join(claude.ErrFailed, errors.New("deadline")), http.StatusBadGateway, "failed"},
	} {
		repo := &memoryRuns{}
		as, serviceToken, _ := runsHandler(t, &fakeModel{err: tc.err}, repo)
		status, body := testutil.Do(t, as(serviceToken("svc-cv", "svc-cv", "agents:write")), http.MethodPost, runsPath, runInput)
		if status != tc.status || body["error"] != tc.outcome || len(repo.runs) != 1 || repo.runs[0].Outcome != tc.outcome {
			t.Errorf("%v: %d %v %+v", tc.err, status, body, repo.runs)
		}
		if tc.outcome == "usage_limit" && body["until"] != "2026-12-01T04:00:00Z" {
			t.Errorf("until: %v", body["until"])
		}
	}
	model := &fakeModel{output: json.RawMessage(`{}`)}
	as, serviceToken, _ := runsHandler(t, model, &memoryRuns{})
	cv := as(serviceToken("svc-cv", "svc-cv", "agents:write"))
	if status, body := testutil.Do(t, cv, http.MethodPost, runsPath, map[string]any{"task": "write"}); status != http.StatusUnprocessableEntity || testutil.ErrorCode(body) != "VALIDATION_FAILED" {
		t.Fatalf("missing fields: %d %v", status, body)
	}
	if status, _ := testutil.Do(t, cv, http.MethodPost, runsPath, "{"); status != http.StatusUnprocessableEntity {
		t.Fatalf("bad JSON: %d", status)
	}
	equal(t, len(model.asked), 0)
}
