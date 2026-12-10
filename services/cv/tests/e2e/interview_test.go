package e2e_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"cv/tests/testutil"
)

func TestInterviewPrepEndToEnd(t *testing.T) {
	interview, err := os.ReadFile("../testdata/agents/interview.json")
	if err != nil {
		t.Fatal(err)
	}
	stories, err := os.ReadFile("../testdata/agents/stories.json")
	if err != nil {
		t.Fatal(err)
	}
	agents := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"has_token":true,"model":"claude-sonnet-5-5"}`))
			return
		}
		var run map[string]any
		_ = json.NewDecoder(r.Body).Decode(&run)
		output := json.RawMessage(`{"role":"Run the Snowflake platform","requirements":[{"name":"Terraform","importance":"must","quote":"Terraform"}]}`)
		switch run["task"] {
		case "interview":
			output = interview
		case "stories":
			output = stories
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"output": output, "model": "claude-sonnet-5-5"})
	}))
	t.Cleanup(agents.Close)
	schema := testutil.NewSchema(t)
	migrateBinaryOK(t, schema.URL)
	base := startServer(t, schema, sourcesServer(t), "CV_WRITER=claude", "AGENTS_SERVICE_URL="+agents.URL)
	path := base + "/jobs/" + jobID + "/interview-prep"

	if status, none := call(t, http.MethodGet, path+"?language=ro", nil); status != http.StatusOK || none["status"] != "none" || none["language"] != "ro" {
		t.Fatalf("none: %d %v", status, none)
	}
	status, writing := call(t, http.MethodPost, path, map[string]any{"language": "en", "round": "final"})
	if status != http.StatusAccepted || writing["status"] != "writing" || writing["round"] != "final" {
		t.Fatalf("writing: %d %v", status, writing)
	}
	var ready map[string]any
	for range 200 {
		if _, ready = call(t, http.MethodGet, path+"?round=final", nil); ready["status"] != "writing" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if ready["status"] != "ready" || ready["id"] != writing["id"] || len(ready["questions"].([]any)) != 6 || len(ready["pitch"].([]any)) != 3 ||
		ready["refused"] != float64(2) {
		t.Fatalf("ready: %v", ready)
	}
	_, bank := call(t, http.MethodGet, base+"/stories?language=en", nil)
	if bank["status"] != "ready" || len(bank["stories"].([]any)) != 2 {
		t.Fatalf("the bank was written first: %v", bank)
	}
	story := base + "/stories/" + bank["stories"].([]any)[1].(map[string]any)["id"].(string)
	if status, edited := call(t, http.MethodPut, story, map[string]any{"title": "Mine", "situation": "S", "task": "T", "action": "A", "result": "R",
		"reflection": "F"}); status != http.StatusOK || edited["edited_at"] == nil || edited["status"] != "ok" {
		t.Fatalf("story edited: %d %v", status, edited)
	}
	sentence := ready["pitch"].([]any)[2].(string)
	status, claim := call(t, http.MethodPost, base+"/refused-claims", map[string]any{"text": sentence, "interview_prep_id": ready["id"]})
	if status != http.StatusCreated || claim["text"] != sentence {
		t.Fatalf("refused: %d %v", status, claim)
	}
	prep := base + "/interview-prep/" + ready["id"].(string)
	if status, edited := call(t, http.MethodPut, prep, map[string]any{"questions": []map[string]any{{"id": "q1", "text": "Mine?", "answer": []string{"My answer."}}},
		"pitch": []string{"I am me.", "I build pipelines."}}); status != http.StatusOK || edited["edited_at"] == nil || len(edited["pitch"].([]any)) != 2 {
		t.Fatalf("edited: %d %v", status, edited)
	}
	response, err := http.DefaultClient.Do(signed(t, http.MethodGet, prep+"/file?format=docx"))
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Disposition") != "attachment; filename=Andrei_Popescu_Interview_Capgemini_Romania.docx" {
		t.Fatalf("file: %d %v", response.StatusCode, response.Header)
	}
	if status, _ := call(t, http.MethodDelete, prep, nil); status != http.StatusNoContent {
		t.Fatalf("delete: %d", status)
	}
	if status, _ := call(t, http.MethodDelete, base+"/refused-claims/"+claim["id"].(string), nil); status != http.StatusNoContent {
		t.Fatalf("claim taken back: %d", status)
	}
	if status, _ := call(t, http.MethodDelete, story, nil); status != http.StatusNoContent {
		t.Fatalf("story deleted: %d", status)
	}
	status, again := call(t, http.MethodPost, base+"/stories", map[string]any{"language": "en"})
	if status != http.StatusAccepted || again["status"] != "writing" {
		t.Fatalf("bank written again: %d %v", status, again)
	}
	for range 200 {
		if _, bank = call(t, http.MethodGet, base+"/stories", nil); bank["status"] != "writing" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if bank["status"] != "ready" || len(bank["stories"].([]any)) != 2 {
		t.Fatalf("bank again: %v", bank)
	}
}

func signed(t *testing.T, method, url string) *http.Request {
	t.Helper()
	request, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	return request
}
