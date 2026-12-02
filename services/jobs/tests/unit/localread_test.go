package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	platformauth "forge.local/platform-auth-go"

	"jobs/internal/localread"
)

func equal(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("\n got: %#v\nwant: %#v", got, want)
	}
}

type fakeRunner struct {
	answer func(localread.Request) (json.RawMessage, error)
	asked  []localread.Request
}

func (f *fakeRunner) Run(_ context.Context, req localread.Request) (json.RawMessage, error) {
	f.asked = append(f.asked, req)
	return f.answer(req)
}

func answers(raw string) *fakeRunner {
	return &fakeRunner{answer: func(localread.Request) (json.RawMessage, error) { return json.RawMessage(raw), nil }}
}

func TestLocalReadPromptAndSchemaListTheSameKinds(t *testing.T) {
	var schema struct {
		Properties struct {
			Items struct {
				Items struct {
					Properties struct {
						Kind struct {
							Enum []string `json:"enum"`
						} `json:"kind"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"items"`
		} `json:"properties"`
	}
	if err := json.Unmarshal([]byte(localread.Schema()), &schema); err != nil || strings.Contains(localread.Schema(), "\n") {
		t.Fatalf("schema: %v", err)
	}
	if !slices.Equal(schema.Properties.Items.Items.Properties.Kind.Enum, localread.Kinds) {
		t.Errorf("the schema lists %v, the code %v", schema.Properties.Items.Items.Properties.Kind.Enum, localread.Kinds)
	}
	for _, kind := range localread.Kinds {
		if !strings.Contains(localread.System, "- "+kind+":") {
			t.Errorf("the prompt does not describe %q: the schema alone does not show the kinds to the model", kind)
		}
	}
	prompt := localread.Prompt("  Platform Engineer ", "qualifications", " 5+ years of Linux ")
	if prompt != "Ad: Platform Engineer\nSection: requirements\nLine: 5+ years of Linux" {
		t.Errorf("prompt: %q", prompt)
	}
	if !strings.Contains(localread.Prompt("t", "bonuses", "l"), "Section: nice to have") {
		t.Error("a bonus line says it is nice to have")
	}
}

func TestLocalReadParse(t *testing.T) {
	items, err := localread.Parse(json.RawMessage(`{"items":[{"kind":"skill","name":" BGP "},{"kind":"skill","name":"BGP"},{"kind":"language","name":"German"}]}`))
	if err != nil || !slices.Equal(items, []localread.Item{{Kind: "skill", Name: "BGP"}, {Kind: "language", Name: "German"}}) {
		t.Fatalf("items: %v %v", items, err)
	}
	if items, err := localread.Parse(json.RawMessage(`{"items":[]}`)); err != nil || items == nil || len(items) != 0 {
		t.Errorf("a line with no requirement: %#v %v", items, err)
	}
	many := `{"items":[` + strings.Repeat(`{"kind":"skill","name":"a"},`, 1) + `{"kind":"skill","name":"b"},{"kind":"skill","name":"c"},{"kind":"skill","name":"d"},{"kind":"skill","name":"e"},` +
		`{"kind":"skill","name":"f"},{"kind":"skill","name":"g"},{"kind":"skill","name":"h"},{"kind":"skill","name":"i"}]}`
	for name, raw := range map[string]string{
		"not JSON":      `nope`,
		"no list":       `{}`,
		"null list":     `{"items":null}`,
		"unknown kind":  `{"items":[{"kind":"tool","name":"x"}]}`,
		"empty name":    `{"items":[{"kind":"skill","name":"  "}]}`,
		"name too long": `{"items":[{"kind":"skill","name":"` + strings.Repeat("x", localread.MaxName+1) + `"}]}`,
		"too many":      many,
	} {
		if _, err := localread.Parse(json.RawMessage(raw)); !errors.Is(err, localread.ErrFailed) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLocalReadReaderAsksWithTheRightRequest(t *testing.T) {
	runner := answers(`{"items":[{"kind":"skill","name":"BGP"}]}`)
	items, err := localread.NewReader(runner, "local", "fast").Read(context.Background(), "Network Engineer", "bonuses", "BGP is a plus")
	if err != nil || len(items) != 1 {
		t.Fatalf("read: %v %v", items, err)
	}
	req := runner.asked[0]
	equal(t, []string{req.Task, req.Provider, req.Model, req.System, req.Schema}, []string{"requirements", "local", "fast", localread.System, localread.Schema()})
	equal(t, req.Prompt, "Ad: Network Engineer\nSection: nice to have\nLine: BGP is a plus")

	down := &fakeRunner{answer: func(localread.Request) (json.RawMessage, error) { return nil, localread.ErrUnavailable }}
	if _, err := localread.NewReader(down, "local", "").Read(context.Background(), "t", "qualifications", "l"); !errors.Is(err, localread.ErrUnavailable) {
		t.Errorf("unavailable: %v", err)
	}
	if _, err := localread.NewReader(answers(`{"items":[{"kind":"x","name":"y"}]}`), "local", "").Read(context.Background(), "t", "qualifications", "l"); !errors.Is(err, localread.ErrFailed) {
		t.Errorf("a bad answer: %v", err)
	}
}

func TestLocalReadSameSkill(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		same bool
	}{
		{"CI/CD", "ci cd", true},
		{"Kubernetes", "kubernetes", true},
		{"REST", "REST APIs", true},
		{"Docker", "Docker containerization", true},
		{"Go", "algorithms", false},
		{"Python", "Java", false},
		{"C", "C++", false},
		{"BSc and/or MSc in Computer Science, Software Engineering, or a related field", "BSc/MSc in Computer Science, Software Engineering, or related field", true},
		{"5+ years of Linux administration", "5+ years Linux", true},
		{"experience managing AI-first engineering", "engineering management", false},
		{"", "", true},
	} {
		if got := localread.SameSkill(tc.a, tc.b); got != tc.same {
			t.Errorf("%q and %q: %v, want %v", tc.a, tc.b, got, tc.same)
		}
	}
}

func TestLocalReadMeasure(t *testing.T) {
	score := localread.Measure([]localread.Line{
		{Labels: []localread.Item{{Kind: "skill", Name: "BGP"}, {Kind: "skill", Name: "OSPF"}, {Kind: "trait", Name: "teamwork"}},
			Read: []localread.Item{{Kind: "skill", Name: "BGP"}, {Kind: "skill", Name: "MPLS"}, {Kind: "trait", Name: "teamwork"}}},
		{Labels: []localread.Item{{Kind: "certification", Name: "CCNP"}}, Read: []localread.Item{{Kind: "skill", Name: "CCNP"}}},
		{Labels: []localread.Item{{Kind: "trait", Name: "curiosity"}}, Read: nil},
		{Labels: nil, Read: []localread.Item{{Kind: "skill", Name: "Python"}}},
		{Labels: nil, Read: nil},
	})
	equal(t, []int{score.Lines, score.Labeled, score.Found, score.KindRight, score.Read, score.Right, score.Empty, score.Quiet, score.WithLabels, score.Understood},
		[]int{5, 3, 2, 1, 4, 2, 3, 2, 2, 2})
	equal(t, []float64{score.Recall(), score.Precision(), score.KindAccuracy(), score.QuietRate(), score.LineRecall()}, []float64{2.0 / 3, 0.5, 0.5, 2.0 / 3, 1})
	partial := localread.Measure([]localread.Line{
		{Labels: []localread.Item{{Kind: "skill", Name: "BGP"}, {Kind: "skill", Name: "OSPF"}}, Read: []localread.Item{{Kind: "skill", Name: "BGP"}}},
		{Labels: []localread.Item{{Kind: "skill", Name: "MPLS"}}, Read: nil},
	})
	equal(t, []float64{partial.LineRecall(), partial.Recall()}, []float64{0.5, 1.0 / 3})
	empty := localread.Score{}
	equal(t, []float64{empty.Recall(), empty.Precision(), empty.KindAccuracy(), empty.QuietRate(), empty.LineRecall()}, []float64{1, 1, 1, 1, 1})
}

type fakeDictionary map[string][]string

func (d fakeDictionary) Find(text string) []string { return d[text] }

func labeledLines() []localread.Labeled {
	return []localread.Labeled{
		{ID: "a", JobTitle: "SRE", Section: "qualifications", Line: "knows Docker", Items: []localread.Item{{Kind: "skill", Name: "Docker"}}},
		{ID: "b", JobTitle: "SRE", Section: "qualifications", Line: "BGP and OSPF", Items: []localread.Item{{Kind: "skill", Name: "BGP"}, {Kind: "skill", Name: "OSPF"}}},
		{ID: "c", JobTitle: "SRE", Section: "bonuses", Line: "CCNP", Items: []localread.Item{{Kind: "certification", Name: "CCNP"}}},
		{ID: "d", JobTitle: "SRE", Section: "bonuses", Line: "free lunch"},
	}
}

func TestLocalReadUnreadAreTheLinesTheDictionaryMisses(t *testing.T) {
	unread := localread.Unread(labeledLines(), fakeDictionary{"knows Docker": {"Docker"}})
	var ids []string
	for _, line := range unread {
		ids = append(ids, line.ID)
	}
	equal(t, ids, []string{"b", "c", "d"})
}

func TestLocalReadRunKeepsEachResultAndResumes(t *testing.T) {
	lines := labeledLines()[1:]
	path := filepath.Join(t.TempDir(), "run.jsonl")
	runner := &fakeRunner{answer: func(req localread.Request) (json.RawMessage, error) {
		switch {
		case strings.Contains(req.Prompt, "BGP and OSPF"):
			return json.RawMessage(`{"items":[{"kind":"skill","name":"BGP"},{"kind":"skill","name":"OSPF"}]}`), nil
		case strings.Contains(req.Prompt, "CCNP"):
			return json.RawMessage(`not an object`), nil
		}
		return json.RawMessage(`{"items":[]}`), nil
	}}
	done, err := localread.LoadResults(path)
	if err != nil || len(done) != 0 {
		t.Fatalf("no file is no results: %v %v", done, err)
	}
	keep := func(r localread.Result) error { return localread.Keep(path, r) }
	// The first line is done already: the run does not ask for it.
	done["b"] = localread.Result{ID: "b", Read: []localread.Item{{Kind: "skill", Name: "BGP"}}}
	if err := localread.Run(context.Background(), localread.NewReader(runner, "local", "fast"), lines, done, keep); err != nil {
		t.Fatal(err)
	}
	equal(t, len(runner.asked), 2)
	if done["c"].Error == "" || done["d"].Error != "" || len(done["b"].Read) != 1 {
		t.Errorf("results: %+v", done)
	}
	kept, err := localread.LoadResults(path)
	if err != nil || len(kept) != 2 || kept["c"].Error == "" {
		t.Fatalf("kept: %v %v", kept, err)
	}

	eval := localread.Evaluate(lines, done)
	equal(t, []int{eval.Asked, eval.Failed, eval.Score.Labeled, eval.Score.Found}, []int{3, 1, 3, 1})
	if eval.Passes(0.9, 0.7) || !eval.Passes(0.5, 0.3) {
		t.Errorf("gate: %+v", eval)
	}
	if !strings.Contains(eval.Row("fast"), "fast") || !strings.HasPrefix(localread.Header, "alias") {
		t.Errorf("row: %q", eval.Row("fast"))
	}
	misses := localread.Misses(lines, done, 5)
	if len(misses) != 2 || !strings.Contains(misses[0], "OSPF") || !strings.Contains(misses[1], "CCNP") {
		t.Errorf("misses: %v", misses)
	}
	if got := localread.Misses(lines, done, 1); len(got) != 1 {
		t.Errorf("limit: %v", got)
	}
	long := localread.Misses([]localread.Labeled{{ID: "x", Line: strings.Repeat("é", 200), Items: []localread.Item{{Kind: "skill", Name: "Z"}}}}, map[string]localread.Result{"x": {ID: "x"}}, 1)
	if len(long) != 1 || !strings.Contains(long[0], "…") {
		t.Errorf("a long line is clipped: %v", long)
	}
	if empty := localread.Evaluate(lines, map[string]localread.Result{}); empty.Asked != 0 || empty.Seconds != 0 {
		t.Errorf("no results: %+v", empty)
	}

	down := &fakeRunner{answer: func(localread.Request) (json.RawMessage, error) { return nil, localread.ErrUnavailable }}
	if err := localread.Run(context.Background(), localread.NewReader(down, "local", ""), lines, map[string]localread.Result{}, keep); !errors.Is(err, localread.ErrUnavailable) {
		t.Errorf("a gateway that is off stops the run: %v", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := localread.Run(cancelled, localread.NewReader(runner, "local", ""), lines, map[string]localread.Result{}, keep); !errors.Is(err, localread.ErrUnavailable) {
		t.Errorf("a cancelled run: %v", err)
	}
	failing := func(localread.Result) error { return errors.New("disk full") }
	if err := localread.Run(context.Background(), localread.NewReader(runner, "local", ""), lines, map[string]localread.Result{}, failing); err == nil {
		t.Error("a result that cannot be kept stops the run")
	}
}

func TestLocalReadPartSplitsTheLinesInTwo(t *testing.T) {
	lines := labeledLines()
	ids := func(part string) []string {
		got, err := localread.Part(lines, part)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, line := range got {
			out = append(out, line.ID)
		}
		return out
	}
	equal(t, ids("train"), []string{"a", "c"})
	equal(t, ids("val"), []string{"b", "d"})
	equal(t, ids("all"), []string{"a", "b", "c", "d"})
	if _, err := localread.Part(lines, "test"); err == nil {
		t.Error("an unknown part is an error")
	}
}

func TestLocalReadReaderWithAnotherSystemPrompt(t *testing.T) {
	runner := answers(`{"items":[]}`)
	reader := localread.NewReader(runner, "local", "fast")
	if _, err := reader.WithSystem("Another prompt.").Read(context.Background(), "t", "qualifications", "l"); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.Read(context.Background(), "t", "qualifications", "l"); err != nil {
		t.Fatal(err)
	}
	equal(t, []string{runner.asked[0].System, runner.asked[1].System}, []string{"Another prompt.", localread.System})
}

func TestLocalReadResultsFileErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.jsonl")
	if err := os.WriteFile(bad, []byte("{\"id\":\"a\"}\nnot json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := localread.LoadResults(bad); err == nil {
		t.Error("a broken line is an error")
	}
	if _, err := localread.LoadResults(dir); err == nil {
		t.Error("a directory is not a results file")
	}
	if err := localread.Keep(filepath.Join(dir, "missing", "run.jsonl"), localread.Result{ID: "a"}); err == nil {
		t.Error("a results file in a missing folder is an error")
	}
	if _, err := localread.LoadLabeled(filepath.Join(dir, "none.json")); err == nil {
		t.Error("missing labels")
	}
	notJSON := filepath.Join(dir, "labels.json")
	_ = os.WriteFile(notJSON, []byte("{"), 0o644)
	if _, err := localread.LoadLabeled(notJSON); err == nil {
		t.Error("broken labels")
	}
	lines, err := localread.LoadLabeled("testdata/local-llm/requirements.json")
	if err != nil || len(lines) < 700 || lines[0].JobTitle == "" {
		t.Errorf("the labels carry the ad's title: %d %v", len(lines), err)
	}
}

type fakeMinter struct {
	tenants []string
	err     error
}

func (m *fakeMinter) Token(_ context.Context, options platformauth.S2SRequestOptions) (string, error) {
	m.tenants = append(m.tenants, options.TenantID)
	return "tok", m.err
}

func TestLocalReadAgentsClient(t *testing.T) {
	var got map[string]string
	var auth string
	status, body := http.StatusOK, `{"output":{"items":[]},"model":"fast","provider":"local"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		got = nil
		_ = json.NewDecoder(r.Body).Decode(&got)
		if r.URL.Path != "/api/v1/runs" || r.Method != http.MethodPost {
			t.Errorf("request: %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	minter := &fakeMinter{}
	agents := localread.NewAgents(localread.AgentsConfig{URL: server.URL, TenantID: "tenant-1", Tokens: minter})
	req := localread.Request{Task: "requirements", System: "s", Prompt: "p", Schema: "{}", Provider: "local", Model: "fast"}

	out, err := agents.Run(context.Background(), req)
	if err != nil || string(out) != `{"items":[]}` {
		t.Fatalf("run: %s %v", out, err)
	}
	equal(t, got, map[string]string{"task": "requirements", "system": "s", "prompt": "p", "schema": "{}", "provider": "local", "model": "fast"})
	equal(t, []string{auth, strings.Join(minter.tenants, ",")}, []string{"Bearer tok", "tenant-1"})

	for name, tc := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"local off":           {503, `{"error":"local_unavailable"}`, localread.ErrUnavailable},
		"claude has no token": {503, `{"error":"no_token"}`, localread.ErrUnavailable},
		"usage limit":         {429, `{"error":"usage_limit"}`, localread.ErrUnavailable},
		"unusable answer":     {502, `{"error":"failed"}`, localread.ErrFailed},
		"a refusal":           {422, `{"error":{"code":"VALIDATION_FAILED"}}`, localread.ErrFailed},
		"not an object":       {200, `{"output":"text"}`, localread.ErrFailed},
		"no output":           {200, `{}`, localread.ErrFailed},
	} {
		status, body = tc.status, tc.body
		if _, err := agents.Run(context.Background(), req); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}

	if _, err := localread.NewAgents(localread.AgentsConfig{URL: server.URL, Tokens: &fakeMinter{err: errors.New("no token")}}).Run(context.Background(), req); !errors.Is(err, localread.ErrUnavailable) {
		t.Errorf("a token that cannot be minted: %v", err)
	}
	server.Close()
	if _, err := agents.Run(context.Background(), req); !errors.Is(err, localread.ErrUnavailable) {
		t.Errorf("a service that is off: %v", err)
	}
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { time.Sleep(300 * time.Millisecond) }))
	defer slow.Close()
	if _, err := localread.NewAgents(localread.AgentsConfig{URL: slow.URL, Deadline: 50 * time.Millisecond}).Run(context.Background(), req); !errors.Is(err, localread.ErrUnavailable) {
		t.Errorf("a deadline: %v", err)
	}
	if _, err := localread.NewAgents(localread.AgentsConfig{URL: "http://%zz"}).Run(context.Background(), req); !errors.Is(err, localread.ErrUnavailable) {
		t.Errorf("a bad address: %v", err)
	}
}

func TestLocalReadAgentsEmbedsForATenant(t *testing.T) {
	var got map[string][]string
	var path string
	status, body := http.StatusOK, `{"vectors":[[0.1,0.2],[0.3,0.4]],"model":"embed"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		got = nil
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	minter := &fakeMinter{}
	agents := localread.NewAgents(localread.AgentsConfig{URL: server.URL, TenantID: "not-this-one", Tokens: minter})

	vectors, err := agents.EmbedFor(context.Background(), "tenant-9", []string{"one", "two"})
	if err != nil {
		t.Fatal(err)
	}
	equal(t, vectors, [][]float32{{0.1, 0.2}, {0.3, 0.4}})
	equal(t, []any{path, got, minter.tenants}, []any{"/api/v1/embeddings", map[string][]string{"input": {"one", "two"}}, []string{"tenant-9"}})

	for name, tc := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"local off":     {503, `{"error":"local_unavailable"}`, localread.ErrUnavailable},
		"a refusal":     {422, `{"error":{"code":"VALIDATION_FAILED"}}`, localread.ErrFailed},
		"fewer vectors": {200, `{"vectors":[[0.1]]}`, localread.ErrFailed},
		"not JSON":      {200, `nope`, localread.ErrFailed},
	} {
		status, body = tc.status, tc.body
		if _, err := agents.EmbedFor(context.Background(), "t", []string{"one", "two"}); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	server.Close()
	if _, err := agents.EmbedFor(context.Background(), "t", []string{"one"}); !errors.Is(err, localread.ErrUnavailable) {
		t.Errorf("a service that is off: %v", err)
	}
}

func TestLocalReadAgentsConfigFromEnv(t *testing.T) {
	for _, name := range []string{"AGENTS_SERVICE_URL", "AGENTS_TENANT_ID", "GATEKEEPER_CLIENT_ID", "GATEKEEPER_CLIENT_SECRET", "GATEKEEPER_TOKEN_ENDPOINT"} {
		t.Setenv(name, "")
	}
	cfg, err := localread.AgentsConfigFromEnv()
	if err != nil || cfg.URL != "http://localhost:5060" || cfg.Tokens != nil || cfg.Deadline != localread.DefaultDeadline {
		t.Fatalf("defaults: %+v %v", cfg, err)
	}
	t.Setenv("AGENTS_SERVICE_URL", " http://agents:5060/ ")
	t.Setenv("AGENTS_TENANT_ID", "t-1")
	t.Setenv("GATEKEEPER_CLIENT_ID", "svc-cv")
	t.Setenv("GATEKEEPER_CLIENT_SECRET", "secret")
	t.Setenv("GATEKEEPER_TOKEN_ENDPOINT", "http://gatekeeper:5000/auth/token")
	cfg, err = localread.AgentsConfigFromEnv()
	if err != nil || cfg.URL != "http://agents:5060" || cfg.TenantID != "t-1" || cfg.Tokens == nil {
		t.Fatalf("set: %+v %v", cfg, err)
	}
	t.Setenv("GATEKEEPER_TOKEN_ENDPOINT", "")
	if _, err := localread.AgentsConfigFromEnv(); err == nil {
		t.Error("credentials with no token endpoint are refused")
	}
}
