package e2e_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"

	"applications/tests/testutil"
)

// startServer runs the service binary against databaseURL and returns the
// /api/v1 base url; the server is stopped when the test ends.
func startServer(t *testing.T, schema testutil.TestSchema) string {
	t.Helper()
	port := freePort(t)
	server := command(t, "server", append(append(serverEnv(t), asPerson(t, schema)...), "ENV=testing", "PORT="+strconv.Itoa(port))...)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = server.Process.Signal(syscall.SIGTERM)
		if err := server.Wait(); err != nil {
			t.Errorf("graceful shutdown must exit 0: %v", err)
		}
	})
	base := "http://127.0.0.1:" + strconv.Itoa(port) + "/api/v1"
	for range 200 {
		if response, err := http.Get(base + "/health/live"); err == nil {
			response.Body.Close()
			return base
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("service did not start")
	return ""
}

func call(t *testing.T, method, url string, payload any) (int, map[string]any) {
	t.Helper()
	var body bytes.Buffer
	if payload != nil {
		if err := json.NewEncoder(&body).Encode(payload); err != nil {
			t.Fatal(err)
		}
	}
	request, err := http.NewRequest(method, url, &body)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	decoded := map[string]any{}
	if response.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(response.Body).Decode(&decoded); err != nil {
			t.Fatalf("%s %s: %d non-JSON response: %v", method, url, response.StatusCode, err)
		}
	}
	return response.StatusCode, decoded
}

func TestApplicationsContractEndToEnd(t *testing.T) {
	schema := testutil.NewSchema(t)
	migrateBinaryOK(t, schema.URL)
	base := startServer(t, schema)
	applications, skips := base+"/applications", base+"/skips"

	if status, list := call(t, http.MethodGet, applications, nil); status != http.StatusOK || fmt.Sprint(list["items"]) != "[]" {
		t.Fatalf("GET /applications: %d %v", status, list)
	}
	first, second := uuid.NewString(), uuid.NewString()
	status, saved := call(t, http.MethodPut, applications+"/"+first, map[string]any{"status": "saved"})
	if status != http.StatusOK || saved["status"] != "saved" || saved["saved_at"] == nil || saved["cv_ready_at"] != nil {
		t.Fatalf("PUT saved: %d %v", status, saved)
	}
	call(t, http.MethodPut, applications+"/"+second, map[string]any{"status": "cv_ready"})
	call(t, http.MethodPut, applications+"/"+first, map[string]any{"status": "applied"})
	status, kept := call(t, http.MethodPut, applications+"/"+first, map[string]any{"status": "cv_ready"})
	if status != http.StatusOK || kept["status"] != "applied" || kept["applied_at"] == nil || kept["cv_ready_at"] == nil ||
		kept["saved_at"] != saved["saved_at"] {
		t.Fatalf("a new CV on an applied job: %d %v", status, kept)
	}
	_, list := call(t, http.MethodGet, applications, nil)
	items := list["items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["job_id"] != first {
		t.Fatalf("most recently changed first: %v", list)
	}
	for _, tc := range []struct {
		path    string
		payload any
		field   string
	}{
		{applications + "/" + first, map[string]any{"status": "hired"}, "status"},
		{applications + "/not-a-uuid", map[string]any{"status": "saved"}, "job_id"},
	} {
		status, body := call(t, http.MethodPut, tc.path, tc.payload)
		envelope, _ := body["error"].(map[string]any)
		details, _ := envelope["context"].(map[string]any)
		if status != http.StatusUnprocessableEntity || details["field"] != tc.field {
			t.Fatalf("PUT %s: %d %v", tc.path, status, body)
		}
	}
	if status, _ := call(t, http.MethodDelete, applications+"/"+second, nil); status != http.StatusNoContent {
		t.Fatalf("DELETE: %d", status)
	}
	if status, body := call(t, http.MethodDelete, applications+"/"+second, nil); status != http.StatusNotFound || testutil.ErrorCode(body) != "NOT_FOUND" {
		t.Fatalf("DELETE again: %d %v", status, body)
	}

	for _, job := range []string{first, second, first} {
		if status, _ := call(t, http.MethodPut, skips+"/"+job, nil); status != http.StatusNoContent {
			t.Fatalf("PUT /skips: %d", status)
		}
	}
	if _, list := call(t, http.MethodGet, skips, nil); fmt.Sprint(list["job_ids"]) != fmt.Sprint([]string{first, second}) {
		t.Fatalf("GET /skips: %v", list)
	}
	if status, _ := call(t, http.MethodDelete, skips+"/"+uuid.NewString(), nil); status != http.StatusNoContent {
		t.Fatalf("DELETE a skip that is not there: %d", status)
	}
	if status, _ := call(t, http.MethodDelete, skips, nil); status != http.StatusNoContent {
		t.Fatalf("DELETE /skips: %d", status)
	}
	if _, list := call(t, http.MethodGet, skips, nil); fmt.Sprint(list["job_ids"]) != "[]" {
		t.Fatalf("after clear: %v", list)
	}
}

func TestApplicationTrackingEndToEnd(t *testing.T) {
	schema := testutil.NewSchema(t)
	migrateBinaryOK(t, schema.URL)
	base := startServer(t, schema)
	job := base + "/applications/" + uuid.NewString()
	field := func(body map[string]any) any {
		envelope, _ := body["error"].(map[string]any)
		details, _ := envelope["context"].(map[string]any)
		return details["field"]
	}

	if status, body := call(t, http.MethodPost, job+"/interviews", map[string]any{"round": "hr", "format": "video", "starts_at": "2026-12-10T14:00:00+02:00", "minutes": 30}); status != http.StatusNotFound {
		t.Fatalf("an interview needs an application: %d %v", status, body)
	}
	call(t, http.MethodPut, job, map[string]any{"status": "applied"})
	status, contacted := call(t, http.MethodPut, job, map[string]any{"status": "contacted", "channel": "phone", "contact_note": "HR", "at": "2026-12-01T09:00:00Z"})
	if status != http.StatusOK || contacted["contact_channel"] != "phone" || contacted["contact_note"] != "HR" || contacted["contacted_at"] == nil ||
		fmt.Sprint(contacted["interviews"]) != "[]" {
		t.Fatalf("PUT contacted: %d %v", status, contacted)
	}
	status, interview := call(t, http.MethodPost, job+"/interviews",
		map[string]any{"round": "technical", "format": "onsite", "starts_at": "2026-12-10T14:00:00+02:00", "minutes": 90, "place": "Office"})
	if status != http.StatusCreated || interview["place"] != "Office" || interview["with_whom"] != nil {
		t.Fatalf("POST interview: %d %v", status, interview)
	}
	interviewURL := job + "/interviews/" + interview["id"].(string)
	status, updated := call(t, http.MethodPut, interviewURL, map[string]any{"round": "final", "format": "video", "starts_at": "2026-12-11T09:00:00Z", "minutes": 45})
	if status != http.StatusOK || updated["round"] != "final" || updated["place"] != nil {
		t.Fatalf("PUT interview: %d %v", status, updated)
	}
	status, noted := call(t, http.MethodPut, job+"/note", map[string]any{"note": "ask about remote"})
	if status != http.StatusOK || noted["note"] != "ask about remote" || noted["status"] != "interview" || noted["interview_at"] == nil ||
		len(noted["interviews"].([]any)) != 1 {
		t.Fatalf("PUT note: %d %v", status, noted)
	}
	status, closed := call(t, http.MethodPut, job, map[string]any{"status": "closed", "outcome": "accepted"})
	if status != http.StatusOK || closed["outcome"] != "accepted" || closed["closed_at"] == nil || closed["contact_channel"] != "phone" {
		t.Fatalf("PUT closed: %d %v", status, closed)
	}
	for _, tc := range []struct {
		method, path string
		payload      any
		field        string
	}{
		{http.MethodPut, job, map[string]any{"status": "closed"}, "outcome"},
		{http.MethodPut, job, map[string]any{"status": "offer", "channel": "email"}, "channel"},
		{http.MethodPut, job, map[string]any{"status": "offer", "at": "2999-01-01T00:00:00Z"}, "at"},
		{http.MethodPost, job + "/interviews", map[string]any{"round": "hr", "format": "video", "starts_at": "soon", "minutes": 30}, "starts_at"},
		{http.MethodDelete, job + "/interviews/nope", nil, "id"},
	} {
		if status, body := call(t, tc.method, tc.path, tc.payload); status != http.StatusUnprocessableEntity || field(body) != tc.field {
			t.Fatalf("%s %s: %d %v", tc.method, tc.path, status, body)
		}
	}
	_, list := call(t, http.MethodGet, base+"/applications", nil)
	item := list["items"].([]any)[0].(map[string]any)
	if item["status"] != "closed" || len(item["interviews"].([]any)) != 1 {
		t.Fatalf("GET carries the interviews: %v", list)
	}
	if status, _ := call(t, http.MethodDelete, interviewURL, nil); status != http.StatusNoContent {
		t.Fatalf("DELETE interview: %d", status)
	}
	if status, _ := call(t, http.MethodDelete, interviewURL, nil); status != http.StatusNotFound {
		t.Fatalf("DELETE interview again: %d", status)
	}
}
