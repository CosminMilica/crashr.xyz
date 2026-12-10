package e2e_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cv/tests/testutil"
)

func TestPracticeEndToEnd(t *testing.T) {
	recorded := map[string]json.RawMessage{}
	for _, task := range []string{"interview", "stories", "practice"} {
		raw, err := os.ReadFile("../testdata/agents/" + task + ".json")
		if err != nil {
			t.Fatal(err)
		}
		recorded[task] = raw
	}
	agents := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"has_token":true,"model":"claude-sonnet-5-5"}`))
			return
		}
		var run map[string]any
		_ = json.NewDecoder(r.Body).Decode(&run)
		output, ok := recorded[run["task"].(string)]
		if !ok {
			output = json.RawMessage(`{"role":"Run the Snowflake platform","requirements":[{"name":"Terraform","importance":"must","quote":"Terraform"}]}`)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"output": output, "model": "claude-sonnet-5-5"})
	}))
	t.Cleanup(agents.Close)
	schema := testutil.NewSchema(t)
	migrateBinaryOK(t, schema.URL)
	base := startServer(t, schema, sourcesServer(t), "CV_WRITER=claude", "AGENTS_SERVICE_URL="+agents.URL)
	prep, practice := base+"/jobs/"+jobID+"/interview-prep", base+"/jobs/"+jobID+"/practice"

	if status, none := call(t, http.MethodGet, practice+"?round=hr", nil); status != http.StatusOK || none["status"] != "none" || none["id"] != nil {
		t.Fatalf("none: %d %v", status, none)
	}
	call(t, http.MethodPost, prep, map[string]any{"round": "hr"})
	for range 200 {
		if _, ready := call(t, http.MethodGet, prep+"?round=hr", nil); ready["status"] != "writing" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	status, session := call(t, http.MethodPost, practice, map[string]any{"round": "hr"})
	if status != http.StatusCreated || session["status"] != "asking" || session["total"] != float64(6) {
		t.Fatalf("started: %d %v", status, session)
	}
	id := session["id"].(string)
	actions, messages := base+"/practice/"+id+"/actions", base+"/practice/"+id+"/messages"
	act := func(name string, context map[string]any) (int, map[string]any) {
		return call(t, http.MethodPost, actions, map[string]any{"version": "1.0", "action": map[string]any{"name": name, "surfaceId": "practice-" + id,
			"sourceComponentId": name, "timestamp": "2026-12-10T10:00:00Z", "context": context}})
	}
	if status, acted := act("submit_answer", map[string]any{"answer": "I build pipelines for our internal services."}); status != http.StatusAccepted ||
		acted["status"] != "thinking" {
		t.Fatalf("submitted: %d %v", status, acted)
	}
	var body map[string]any
	for range 200 {
		if _, body = call(t, http.MethodGet, messages+"?after=3", nil); body["status"] != "thinking" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if body["status"] != "feedback" || len(body["messages"].([]any)) != 2 {
		t.Fatalf("feedback: %v", body)
	}
	if feedback, _ := json.Marshal(body["messages"].([]any)[1]); !strings.Contains(string(feedback), `"component":"AnswerFeedback"`) {
		t.Fatalf("feedback screen: %s", feedback)
	}
	if status, acted := act("next", nil); status != http.StatusAccepted || acted["status"] != "asking" {
		t.Fatalf("next: %d %v", status, acted)
	}
	if status, acted := act("finish", nil); status != http.StatusAccepted || acted["status"] != "done" {
		t.Fatalf("finish: %d %v", status, acted)
	}
	_, done := call(t, http.MethodGet, messages, nil)
	summary, _ := json.Marshal(done["messages"].([]any)[len(done["messages"].([]any))-1])
	if done["status"] != "done" || !strings.Contains(string(summary), `"verdict":"solid"`) || !strings.Contains(string(summary), `"verdict":"skipped"`) {
		t.Fatalf("summary: %s", summary)
	}
	if status, _ := act("skip", nil); status != http.StatusConflict {
		t.Fatalf("an ended session takes no action: %d", status)
	}
}
