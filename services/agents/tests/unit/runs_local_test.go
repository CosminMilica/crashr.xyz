package unit_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"agents/internal/local"
	"agents/internal/services"
	"agents/tests/testutil"
)

type fakeLocal struct {
	output     json.RawMessage
	err        error
	vectors    [][]float32
	embedErr   error
	configured bool
	reachable  bool
	asked      []local.Request
	embedded   [][]string
}

func (f *fakeLocal) Run(_ context.Context, req local.Request) (json.RawMessage, error) {
	f.asked = append(f.asked, req)
	return f.output, f.err
}

func (f *fakeLocal) Embed(_ context.Context, texts []string) ([][]float32, string, error) {
	f.embedded = append(f.embedded, texts)
	return f.vectors, "embed", f.embedErr
}

func (f *fakeLocal) Model() string                  { return "fast-alt" }
func (f *fakeLocal) EmbedModel() string             { return "embed" }
func (f *fakeLocal) Configured() bool               { return f.configured }
func (f *fakeLocal) Reachable(context.Context) bool { return f.reachable }

var cvScopes = []string{"agents:write"}

func TestRunsPickTheProvider(t *testing.T) {
	claudeModel, localModel, repo := &fakeModel{output: json.RawMessage(`{"from":"claude"}`)}, &fakeLocal{output: json.RawMessage(`{"from":"local"}`), configured: true}, &memoryRuns{}
	run := services.NewRunService(claudeModel, repo).WithLocal(localModel, map[string]string{"requirements": "local", "analyze": "claude"})
	as, serviceToken, _ := runsHandlerFor(t, run)
	cv := as(serviceToken("svc-cv", "svc-cv", cvScopes...))
	ask := func(task, provider, model string) (int, map[string]any) {
		in := map[string]any{"task": task, "system": "s", "prompt": "p", "schema": "{}"}
		if provider != "" {
			in["provider"] = provider
		}
		if model != "" {
			in["model"] = model
		}
		return testutil.Do(t, cv, http.MethodPost, runsPath, in)
	}
	for _, tc := range []struct {
		name, task, provider, model string
		wantFrom, wantModel         string
	}{
		{"a task set to local", "requirements", "", "", "local", "fast-alt"},
		{"a task set to claude", "analyze", "", "", "claude", "claude-sonnet-5-5"},
		{"a task with no setting", "write", "", "", "claude", "claude-sonnet-5-5"},
		{"claude named over the task's local", "requirements", "claude", "", "claude", "claude-sonnet-5-5"},
		{"local named over the task's claude", "analyze", "local", "fast", "local", "fast"},
		{"local named for a task with no setting", "write", "local", "", "local", "fast-alt"},
		{"a task set to local with Claude's model", "requirements", "", "claude-sonnet-5-5", "local", "fast-alt"},
	} {
		status, answer := ask(tc.task, tc.provider, tc.model)
		if status != http.StatusOK || answer["provider"] != tc.wantFrom || answer["model"] != tc.wantModel ||
			answer["output"].(map[string]any)["from"] != tc.wantFrom {
			t.Errorf("%s: %d %v", tc.name, status, answer)
		}
	}
	equal(t, len(claudeModel.asked), 3)
	equal(t, len(localModel.asked), 4)
	equal(t, localModel.asked[1].Model, "fast")
	equal(t, localModel.asked[3].Model, "")
	var providers []string
	for _, r := range repo.runs {
		providers = append(providers, r.Provider)
	}
	equal(t, providers, []string{"local", "claude", "claude", "claude", "local", "local", "local"})

	if status, body := ask("write", "gpt", ""); status != http.StatusUnprocessableEntity || testutil.ErrorCode(body) != "VALIDATION_FAILED" {
		t.Errorf("an unknown provider: %d %v", status, body)
	}
	equal(t, len(repo.runs), 7)
}

func TestLocalRunsNameEachFailure(t *testing.T) {
	for name, tc := range map[string]struct {
		model   *fakeLocal
		status  int
		outcome string
	}{
		"gateway off":      {&fakeLocal{err: local.ErrUnavailable}, http.StatusServiceUnavailable, "local_unavailable"},
		"unusable answer":  {&fakeLocal{err: local.ErrFailed}, http.StatusBadGateway, "failed"},
		"no local service": {nil, http.StatusServiceUnavailable, "local_unavailable"},
	} {
		repo := &memoryRuns{}
		run := services.NewRunService(&fakeModel{output: json.RawMessage(`{}`)}, repo)
		if tc.model != nil {
			run.WithLocal(tc.model, nil)
		}
		as, serviceToken, _ := runsHandlerFor(t, run)
		in := map[string]any{"task": "requirements", "system": "s", "prompt": "p", "schema": "{}", "provider": "local"}
		status, body := testutil.Do(t, as(serviceToken("svc-cv", "svc-cv", cvScopes...)), http.MethodPost, runsPath, in)
		if status != tc.status || body["error"] != tc.outcome || len(repo.runs) != 1 || repo.runs[0].Outcome != tc.outcome || repo.runs[0].Provider != "local" {
			t.Errorf("%s: %d %v %+v", name, status, body, repo.runs)
		}
	}
}

func TestEmbeddingsReturnTheVectorsAndRecordTheRun(t *testing.T) {
	localModel, repo := &fakeLocal{vectors: [][]float32{{0.1, 0.2}, {0.3, 0.4}}, configured: true}, &memoryRuns{}
	as, serviceToken, issuer := runsHandlerFor(t, services.NewRunService(&fakeModel{}, repo).WithLocal(localModel, nil))
	cv := as(serviceToken("svc-cv", "svc-cv", cvScopes...))
	status, body := testutil.Do(t, cv, http.MethodPost, "/api/v1/embeddings", map[string]any{"input": []string{"one", "two"}})
	if status != http.StatusOK || body["model"] != "embed" || len(body["vectors"].([]any)) != 2 {
		t.Fatalf("embed: %d %v", status, body)
	}
	equal(t, localModel.embedded, [][]string{{"one", "two"}})
	equal(t, len(repo.runs), 1)
	equal(t, []string{repo.runs[0].Task, repo.runs[0].Provider, repo.runs[0].Model, repo.runs[0].Outcome}, []string{"embed", "local", "embed", "ok"})

	for name, input := range map[string]any{
		"no texts":     map[string]any{"input": []string{}},
		"a blank text": map[string]any{"input": []string{"one", "  "}},
		"too long":     map[string]any{"input": []string{strings.Repeat("x", services.MaxEmbedText+1)}},
		"too many":     map[string]any{"input": make([]string, services.MaxEmbedTexts+1)},
	} {
		if status, body := testutil.Do(t, cv, http.MethodPost, "/api/v1/embeddings", input); status != http.StatusUnprocessableEntity || testutil.ErrorCode(body) != "VALIDATION_FAILED" {
			t.Errorf("%s: %d %v", name, status, body)
		}
	}
	if status, _ := testutil.Do(t, cv, http.MethodPost, "/api/v1/embeddings", "{"); status != http.StatusUnprocessableEntity {
		t.Errorf("bad JSON: %d", status)
	}
	equal(t, len(repo.runs), 1)
	largest := make([]string, services.MaxEmbedTexts)
	for i := range largest {
		largest[i] = strings.Repeat("x", services.MaxEmbedText)
	}
	if status, body := testutil.Do(t, cv, http.MethodPost, "/api/v1/embeddings", map[string]any{"input": largest}); status != http.StatusOK {
		t.Fatalf("the largest request fits the body limit: %d %v", status, body)
	}
	equal(t, len(repo.runs), 2)

	user := issuer.Options(platformAuthAudience, platformAuthSubject, platformAuthTenant)
	user.Scopes = cvScopes
	user.ExtraClaims = map[string]any{"azp": "hoply-web"}
	for name, handler := range map[string]http.Handler{"dev identity": as(""), "a person": as(issuer.Token(user))} {
		if status, body := testutil.Do(t, handler, http.MethodPost, "/api/v1/embeddings", map[string]any{"input": []string{"x"}}); status != http.StatusForbidden || testutil.ErrorCode(body) != "PERMISSION_DENIED" {
			t.Errorf("%s: %d %v", name, status, body)
		}
	}
}

func TestEmbeddingsNameEachFailure(t *testing.T) {
	for name, tc := range map[string]struct {
		run    *services.RunService
		status int
		body   string
	}{
		"gateway off": {services.NewRunService(&fakeModel{}, &memoryRuns{}).WithLocal(&fakeLocal{embedErr: local.ErrUnavailable}, nil), http.StatusServiceUnavailable, "local_unavailable"},
		"bad vectors": {services.NewRunService(&fakeModel{}, &memoryRuns{}).WithLocal(&fakeLocal{embedErr: local.ErrFailed}, nil), http.StatusBadGateway, "failed"},
		"no local":    {services.NewRunService(&fakeModel{}, &memoryRuns{}), http.StatusServiceUnavailable, "local_unavailable"},
	} {
		as, serviceToken, _ := runsHandlerFor(t, tc.run)
		status, body := testutil.Do(t, as(serviceToken("svc-cv", "svc-cv", cvScopes...)), http.MethodPost, "/api/v1/embeddings", map[string]any{"input": []string{"x"}})
		if status != tc.status || body["error"] != tc.body {
			t.Errorf("%s: %d %v", name, status, body)
		}
	}
}

func TestLocalStatusSaysWhetherTheModelAnswers(t *testing.T) {
	for name, tc := range map[string]struct {
		run  *services.RunService
		want map[string]any
	}{
		"answering": {services.NewRunService(&fakeModel{}, &memoryRuns{}).WithLocal(&fakeLocal{configured: true, reachable: true}, nil),
			map[string]any{"configured": true, "reachable": true, "model": "fast-alt", "embed_model": "embed"}},
		"off": {services.NewRunService(&fakeModel{}, &memoryRuns{}).WithLocal(&fakeLocal{configured: true}, nil),
			map[string]any{"configured": true, "reachable": false, "model": "fast-alt", "embed_model": "embed"}},
		"not configured": {services.NewRunService(&fakeModel{}, &memoryRuns{}).WithLocal(&fakeLocal{reachable: true}, nil),
			map[string]any{"configured": false, "reachable": false, "model": "fast-alt", "embed_model": "embed"}},
		"no local service": {services.NewRunService(&fakeModel{}, &memoryRuns{}),
			map[string]any{"configured": false, "reachable": false, "model": "fast-alt", "embed_model": "embed"}},
	} {
		as, serviceToken, _ := runsHandlerFor(t, tc.run)
		status, body := testutil.Do(t, as(serviceToken("svc-cv", "svc-cv", cvScopes...)), http.MethodGet, runsPath+"/local", nil)
		if status != http.StatusOK {
			t.Errorf("%s: %d %v", name, status, body)
		}
		equal(t, body, tc.want)
	}
}

func TestParseProviders(t *testing.T) {
	providers, rejected := services.ParseProviders(" requirements=local, analyze = claude ,,write,x=gpt,=local,embed=local")
	equal(t, providers, map[string]string{"requirements": "local", "analyze": "claude", "embed": "local"})
	equal(t, rejected, []string{"write", "x=gpt", "=local"})
	providers, rejected = services.ParseProviders("")
	equal(t, len(providers)+len(rejected), 0)
}
