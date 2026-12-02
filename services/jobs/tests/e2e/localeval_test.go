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
	"sync/atomic"
	"testing"
)

// labelsFile writes labeled lines the dictionary reads nothing from, and returns its path.
func labelsFile(t *testing.T) string {
	t.Helper()
	lines := []map[string]any{
		{"id": "a:qualifications:0", "job_id": "a", "job_title": "Engineer", "section": "qualifications", "line": "can calibrate the frobnicator",
			"items": []map[string]string{{"kind": "skill", "name": "frobnicator calibration"}}},
		{"id": "a:qualifications:1", "job_id": "a", "job_title": "Engineer", "section": "qualifications", "line": "owns the quarterly wibble review",
			"items": []map[string]string{{"kind": "skill", "name": "wibble review"}}},
		{"id": "a:bonuses:0", "job_id": "a", "job_title": "Engineer", "section": "bonuses", "line": "free lunch on fridays", "items": []map[string]string{}},
	}
	raw, err := json.Marshal(lines)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "labels.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// fakeAgents answers each run with the items the labels hold when exact, or an empty list.
func fakeAgents(t *testing.T, exact bool, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		raw, _ := io.ReadAll(r.Body)
		var in map[string]string
		_ = json.Unmarshal(raw, &in)
		w.Header().Set("Content-Type", "application/json")
		items := `[]`
		switch {
		case exact && strings.Contains(in["prompt"], "frobnicator"):
			items = `[{"kind":"skill","name":"frobnicator calibration"}]`
		case exact && strings.Contains(in["prompt"], "wibble"):
			items = `[{"kind":"skill","name":"wibble review"}]`
		}
		_, _ = io.WriteString(w, `{"output":{"items":`+items+`},"model":"`+in["model"]+`","provider":"`+in["provider"]+`"}`)
	}))
	t.Cleanup(server.Close)
	return server
}

func runLocalEval(t *testing.T, env []string, args ...string) (string, int) {
	t.Helper()
	cmd := command(t, "localeval", append([]string{"GATEKEEPER_CLIENT_ID=", "GATEKEEPER_CLIENT_SECRET=", "GATEKEEPER_TOKEN_ENDPOINT="}, env...)...)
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

func TestLocalEvalReadsTheUnreadLinesAndResumes(t *testing.T) {
	var calls atomic.Int32
	server := fakeAgents(t, true, &calls)
	out := filepath.Join(t.TempDir(), "runs")
	args := []string{"-labels", labelsFile(t), "-out", out, "-aliases", "fast, fast-alt", "-misses", "5"}
	text, code := runLocalEval(t, []string{"AGENTS_SERVICE_URL=" + server.URL}, args...)
	if code != 0 || !strings.Contains(text, "3 lines, 3 unread by the dictionary") || !strings.Contains(text, "passes the gate") ||
		!strings.Contains(text, "fast-alt") || !strings.Contains(text, "gate: precision >= 0.90 and recall >= 0.70") {
		t.Fatalf("run: %d\n%s", code, text)
	}
	if calls.Load() != 6 {
		t.Errorf("3 lines on 2 aliases are 6 runs, got %d", calls.Load())
	}
	if _, err := os.Stat(filepath.Join(out, "fast.jsonl")); err != nil {
		t.Errorf("results are kept per alias: %v", err)
	}

	// Run again: every line is kept, so nothing is asked.
	if text, code = runLocalEval(t, []string{"AGENTS_SERVICE_URL=" + server.URL}, args...); code != 0 || calls.Load() != 6 {
		t.Fatalf("a second run asks nothing: %d calls\n%s", calls.Load(), text)
	}

	limited, code := runLocalEval(t, []string{"AGENTS_SERVICE_URL=" + server.URL}, "-labels", labelsFile(t), "-out", filepath.Join(t.TempDir(), "runs"), "-aliases", "tiny", "-limit", "1")
	if code != 0 || !strings.Contains(limited, "1 unread by the dictionary") {
		t.Fatalf("limit: %d\n%s", code, limited)
	}
}

func TestLocalEvalTakesAPartAndAnotherPrompt(t *testing.T) {
	var calls atomic.Int32
	var systems []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		raw, _ := io.ReadAll(r.Body)
		var in map[string]string
		_ = json.Unmarshal(raw, &in)
		systems = append(systems, in["system"])
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"output":{"items":[]}}`)
	}))
	t.Cleanup(server.Close)
	prompt := filepath.Join(t.TempDir(), "system.md")
	if err := os.WriteFile(prompt, []byte("Try this wording."), 0o644); err != nil {
		t.Fatal(err)
	}
	env := []string{"AGENTS_SERVICE_URL=" + server.URL}
	text, code := runLocalEval(t, env, "-labels", labelsFile(t), "-out", t.TempDir(), "-aliases", "fast", "-part", "val", "-system", prompt)
	if code != 0 || !strings.Contains(text, "1 unread by the dictionary") || calls.Load() != 1 || systems[0] != "Try this wording." {
		t.Fatalf("val with another prompt: %d, %d calls, %v\n%s", code, calls.Load(), systems, text)
	}
	if text, code := runLocalEval(t, env, "-labels", labelsFile(t), "-out", t.TempDir(), "-part", "half"); code != 1 || !strings.Contains(text, "unknown part") {
		t.Errorf("an unknown part: %d\n%s", code, text)
	}
	if text, code := runLocalEval(t, env, "-labels", labelsFile(t), "-out", t.TempDir(), "-system", filepath.Join(t.TempDir(), "none.md")); code != 1 || !strings.Contains(text, "localeval:") {
		t.Errorf("a missing prompt file: %d\n%s", code, text)
	}
}

func TestLocalEvalSaysWhenAModelIsBelowTheGate(t *testing.T) {
	var calls atomic.Int32
	server := fakeAgents(t, false, &calls)
	text, code := runLocalEval(t, []string{"AGENTS_SERVICE_URL=" + server.URL}, "-labels", labelsFile(t), "-out", t.TempDir(), "-aliases", "tiny")
	if code != 0 || !strings.Contains(text, "below the gate") || !strings.Contains(text, `missed [frobnicator calibration]`) {
		t.Fatalf("run: %d\n%s", code, text)
	}
}

func TestLocalEvalFailsWhenItCannotRun(t *testing.T) {
	off := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, `{"error":"local_unavailable"}`)
	}))
	t.Cleanup(off.Close)
	if text, code := runLocalEval(t, []string{"AGENTS_SERVICE_URL=" + off.URL}, "-labels", labelsFile(t), "-out", t.TempDir(), "-aliases", "fast"); code != 1 || !strings.Contains(text, "localeval:") {
		t.Errorf("a gateway that is off stops the run: %d\n%s", code, text)
	}
	if text, code := runLocalEval(t, nil, "-labels", filepath.Join(t.TempDir(), "none.json")); code != 1 || !strings.Contains(text, "localeval:") {
		t.Errorf("missing labels: %d\n%s", code, text)
	}
	if text, code := runLocalEval(t, []string{"GATEKEEPER_CLIENT_ID=svc-cv", "GATEKEEPER_CLIENT_SECRET=x"}, "-labels", labelsFile(t), "-out", t.TempDir()); code != 1 || !strings.Contains(text, "localeval:") {
		t.Errorf("credentials with no token endpoint: %d\n%s", code, text)
	}
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := fakeAgents(t, true, &calls)
	if text, code := runLocalEval(t, []string{"AGENTS_SERVICE_URL=" + server.URL}, "-labels", labelsFile(t), "-out", filepath.Join(blocked, "runs")); code != 1 || !strings.Contains(text, "localeval:") {
		t.Errorf("an output folder that cannot be made: %d\n%s", code, text)
	}
	broken := filepath.Join(t.TempDir(), "runs")
	_ = os.MkdirAll(broken, 0o755)
	_ = os.WriteFile(filepath.Join(broken, "fast.jsonl"), []byte("not json\n"), 0o644)
	if text, code := runLocalEval(t, []string{"AGENTS_SERVICE_URL=" + server.URL}, "-labels", labelsFile(t), "-out", broken, "-aliases", "fast"); code != 1 || !strings.Contains(text, "localeval:") {
		t.Errorf("a broken results file: %d\n%s", code, text)
	}
}
