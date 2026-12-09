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
	agents := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"has_token":true,"model":"claude-sonnet-5-5"}`))
			return
		}
		var run map[string]any
		_ = json.NewDecoder(r.Body).Decode(&run)
		output := json.RawMessage(`{"role":"Run the Snowflake platform","requirements":[{"name":"Terraform","importance":"must"}]}`)
		if run["task"] == "interview" {
			output = interview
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
	status, writing := call(t, http.MethodPost, path, map[string]any{"language": "en"})
	if status != http.StatusAccepted || writing["status"] != "writing" {
		t.Fatalf("writing: %d %v", status, writing)
	}
	var ready map[string]any
	for range 200 {
		if _, ready = call(t, http.MethodGet, path, nil); ready["status"] != "writing" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if ready["status"] != "ready" || ready["id"] != writing["id"] || len(ready["questions"].([]any)) != 5 || ready["refused"] != float64(2) {
		t.Fatalf("ready: %v", ready)
	}
	prep := base + "/interview-prep/" + ready["id"].(string)
	if status, edited := call(t, http.MethodPut, prep, map[string]any{"questions": []map[string]any{{"id": "q1", "text": "Mine?"}}}); status != http.StatusOK ||
		edited["edited_at"] == nil {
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
