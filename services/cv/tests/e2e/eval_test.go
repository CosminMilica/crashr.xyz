package e2e_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// evalRun runs the eval binary against an agents service with no token: the writer falls back to the rules and the
// judge answers nothing.
func evalRun(t *testing.T, env []string, args ...string) (string, int) {
	t.Helper()
	agents := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, `{"has_token":false,"model":"claude-sonnet-5-5"}`)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, `{"error":"no_token"}`)
	}))
	t.Cleanup(agents.Close)
	cmd := command(t, "eval", append([]string{"AGENTS_SERVICE_URL=" + agents.URL, "GATEKEEPER_CLIENT_ID=", "GATEKEEPER_CLIENT_SECRET=",
		"GATEKEEPER_TOKEN_ENDPOINT="}, env...)...)
	cmd.Args = append(cmd.Args, args...)
	out, err := cmd.CombinedOutput()
	if exit, ok := err.(*exec.ExitError); ok {
		return string(out), exit.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(out), 0
}

func TestEvalBinaryWritesJudgesAndComparesRuns(t *testing.T) {
	run := filepath.Join(t.TempDir(), "run")
	out, code := evalRun(t, nil, "write", "-cases", "eval/cases", "-out", run, "-only", "finance-fpa-analyst")
	if code != 0 || !strings.Contains(out, "| finance-fpa-analyst | rules |") {
		t.Fatalf("write: %d %s", code, out)
	}
	if out, code := evalRun(t, nil, "letters", "-cases", "eval/cases", "-run", run); code != 0 || !strings.Contains(out, "reason=no_token") {
		t.Fatalf("letters without Claude: %d %s", code, out)
	}
	if out, code := evalRun(t, nil, "compare", "-cases", "eval/cases", "-a", run, "-b", run, "-letters"); code != 0 || !strings.Contains(out, "tie 0 |") {
		t.Fatalf("compare letters: %d %s", code, out)
	}
	for _, args := range [][]string{{"show", "-run", run}, {"judge", "-cases", "eval/cases", "-run", run}} {
		if out, code := evalRun(t, nil, args...); code != 0 || !strings.Contains(out, "finance-fpa-analyst") {
			t.Fatalf("%s: %d %s", args[0], code, out)
		}
	}
	if out, code := evalRun(t, nil, "compare", "-cases", "eval/cases", "-a", run, "-b", run); code != 0 || !strings.Contains(out, "| **total** | a 0 · b 0 · tie 0 |") {
		t.Fatalf("compare: %d %s", code, out)
	}
	for _, args := range [][]string{{}, {"nope"}, {"write", "-cases", "eval/cases", "-only", "nobody", "-out", run}, {"show", "-run", t.TempDir()},
		{"judge", "-run", t.TempDir()}, {"letters", "-run", t.TempDir()}, {"compare", "-a", t.TempDir(), "-b", run}, {"compare", "-a", run, "-b", t.TempDir()}} {
		if _, code := evalRun(t, nil, args...); code != 1 {
			t.Fatalf("%v exits 1, got %d", args, code)
		}
	}
}

func TestEvalBinaryExportsCasesFromTheServices(t *testing.T) {
	id := uuid.NewString()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/profiles/me":
			_, _ = w.Write([]byte(`{"name": "Ana Pop", "skills": ["Go"]}`))
		case "/api/v1/jobs/" + id:
			_, _ = w.Write([]byte(`{"id": "` + id + `", "title": "Platform Engineer", "company": "Acme Cloud"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	dir := filepath.Join(t.TempDir(), "local")
	env := []string{"PROFILE_SERVICE_URL=" + server.URL, "JOBS_SERVICE_URL=" + server.URL}
	if out, code := evalRun(t, env, "export", "-ids", id, "-out", dir); code != 0 || !strings.Contains(out, "saved acme-cloud-platform-engineer") {
		t.Fatalf("export: %d %s", code, out)
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "acme-cloud-platform-engineer.json")); err != nil || !strings.Contains(string(raw), "Ana Pop") {
		t.Fatalf("case: %s %v", raw, err)
	}
	if _, code := evalRun(t, env, "export", "-ids", uuid.NewString(), "-out", dir); code != 1 {
		t.Fatalf("an unknown job exits 1, got %d", code)
	}
	if _, code := evalRun(t, []string{"PROFILE_SERVICE_URL=" + server.URL + "/nowhere"}, "export", "-ids", id); code != 1 {
		t.Fatalf("a missing profile exits 1, got %d", code)
	}
}

// analysisAgents answers every run with an analysis (or the status and body a test sets) and keeps what it was asked.
func analysisAgents(t *testing.T, status *int, body *string) (*httptest.Server, *[]map[string]string) {
	t.Helper()
	var asked []map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		_ = json.NewDecoder(r.Body).Decode(&payload)
		asked = append(asked, payload)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(*status)
		_, _ = io.WriteString(w, *body)
	}))
	t.Cleanup(server.Close)
	return server, &asked
}

func analysisEval(t *testing.T, server *httptest.Server, args ...string) (string, int) {
	t.Helper()
	cmd := command(t, "eval", "AGENTS_SERVICE_URL="+server.URL, "GATEKEEPER_CLIENT_ID=", "GATEKEEPER_CLIENT_SECRET=", "GATEKEEPER_TOKEN_ENDPOINT=")
	cmd.Args = append(cmd.Args, args...)
	out, err := cmd.CombinedOutput()
	if exit, ok := err.(*exec.ExitError); ok {
		return string(out), exit.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(out), 0
}

func TestEvalBinaryAnalyzesJobsOnAProviderAndComparesRuns(t *testing.T) {
	status, body := http.StatusOK, `{"output":{"requirements":[{"name":"Go","importance":"must"}],"role":"r","context":"c","priorities":[],`+
		`"responsibilities":[{"index":0,"theme":"t"}],"traits":[],"terms":["Go"],"seniority":"mid"},"model":"fast-alt","provider":"local"}`
	server, asked := analysisAgents(t, &status, &body)
	local, reference := filepath.Join(t.TempDir(), "local"), filepath.Join(t.TempDir(), "claude")

	out, code := analysisEval(t, server, "analyze", "-out", local, "-provider", "local", "-model", "fast-alt", "-limit", "2")
	if code != 0 || !strings.Contains(out, "2 kept, 0 failed") {
		t.Fatalf("analyze on a local model: %d %s", code, out)
	}
	if got := (*asked)[0]; len(*asked) != 2 || got["task"] != "analyze" || got["provider"] != "local" || got["model"] != "fast-alt" {
		t.Fatalf("the run is asked on the local model: %d %v", len(*asked), got)
	}

	if out, code := analysisEval(t, server, "analyze", "-out", reference, "-limit", "2"); code != 0 || !strings.Contains(out, "2 kept, 0 failed") {
		t.Fatalf("analyze on the default: %d %s", code, out)
	}
	if _, named := (*asked)[2]["provider"]; named {
		t.Errorf("a run that names no provider sends none: %v", (*asked)[2])
	}
	if out, code := analysisEval(t, server, "analyze", "-out", local, "-provider", "local", "-model", "fast-alt", "-limit", "2"); code != 0 || len(*asked) != 4 {
		t.Fatalf("a second run asks nothing: %d %d %s", code, len(*asked), out)
	}

	out, code = analysisEval(t, server, "analysis-compare", "-a", reference, "-b", local, "-limit", "2")
	if code != 0 || !strings.Contains(out, "jobs   2  failed  0") || !strings.Contains(out, "requirements P 1.00 R 1.00 F1 1.00") {
		t.Fatalf("compare: %d %s", code, out)
	}

	status, body = http.StatusServiceUnavailable, `{"error":"local_unavailable"}`
	off := filepath.Join(t.TempDir(), "off")
	if out, code := analysisEval(t, server, "analyze", "-out", off, "-provider", "local", "-limit", "2"); code != 1 || !strings.Contains(out, "run it again to resume") {
		t.Fatalf("a model that is off stops the run: %d %s", code, out)
	}
	status, body = http.StatusBadGateway, `{"error":"failed"}`
	failing := filepath.Join(t.TempDir(), "failing")
	if out, code := analysisEval(t, server, "analyze", "-out", failing, "-limit", "1"); code != 0 || !strings.Contains(out, "1 kept, 1 failed") {
		t.Fatalf("a failed job is kept as a failure: %d %s", code, out)
	}

	for name, args := range map[string][]string{
		"no out":             {"analyze"},
		"no jobs file":       {"analyze", "-out", t.TempDir(), "-jobs", filepath.Join(t.TempDir(), "none.json")},
		"compare no jobs":    {"analysis-compare", "-a", reference, "-b", local, "-jobs", filepath.Join(t.TempDir(), "none.json")},
		"compare bad a":      {"analysis-compare", "-a", "/dev/null/none", "-b", local},
		"results unwritable": {"analyze", "-out", "/dev/null/none", "-limit", "1"},
	} {
		if _, code := analysisEval(t, server, args...); code != 1 {
			t.Errorf("%s exits 1, got %d", name, code)
		}
	}
	empty := filepath.Join(t.TempDir(), "empty.json")
	if err := os.WriteFile(empty, []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, code := analysisEval(t, server, "analyze", "-out", t.TempDir(), "-jobs", empty); code != 1 {
		t.Errorf("no jobs exits 1, got %d", code)
	}
}
