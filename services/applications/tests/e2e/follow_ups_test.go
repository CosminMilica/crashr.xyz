package e2e_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"applications/tests/testutil"
)

func TestFollowUpsEndToEnd(t *testing.T) {
	schema := testutil.NewSchema(t)
	migrateBinaryOK(t, schema.URL)
	base := startServer(t, schema)
	job := base + "/applications/" + uuid.NewString()
	followUps, remind := job+"/follow-ups", job+"/remind"
	details := func(body map[string]any) map[string]any {
		envelope, _ := body["error"].(map[string]any)
		context, _ := envelope["context"].(map[string]any)
		return context
	}
	tomorrow := time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)

	if status, body := call(t, http.MethodPost, followUps, map[string]any{"channel": "email"}); status != http.StatusNotFound {
		t.Fatalf("a follow-up needs an application: %d %v", status, body)
	}
	if status, body := call(t, http.MethodPut, remind, map[string]any{"remind_on": nil}); status != http.StatusNotFound {
		t.Fatalf("a reminder needs an application: %d %v", status, body)
	}
	status, saved := call(t, http.MethodPut, job, map[string]any{"status": "saved"})
	if status != http.StatusOK || saved["remind_on"] != nil || fmt.Sprint(saved["follow_ups"]) != "[]" {
		t.Fatalf("PUT saved: %d %v", status, saved)
	}
	if status, body := call(t, http.MethodPost, followUps, map[string]any{"channel": "email"}); status != http.StatusConflict || details(body)["reason"] != "not_sent" {
		t.Fatalf("no follow-up at saved: %d %v", status, body)
	}
	if status, body := call(t, http.MethodPut, remind, map[string]any{"remind_on": tomorrow}); status != http.StatusConflict || details(body)["reason"] != "not_sent" {
		t.Fatalf("no reminder at saved: %d %v", status, body)
	}

	call(t, http.MethodPut, job, map[string]any{"status": "applied"})
	status, reminded := call(t, http.MethodPut, remind, map[string]any{"remind_on": tomorrow})
	if status != http.StatusOK || reminded["remind_on"] != tomorrow || reminded["status"] != "applied" {
		t.Fatalf("PUT remind: %d %v", status, reminded)
	}
	status, followUp := call(t, http.MethodPost, followUps, map[string]any{"channel": "linkedin", "note": " Short message "})
	if status != http.StatusCreated || followUp["channel"] != "linkedin" || followUp["note"] != "Short message" || followUp["sent_at"] == nil {
		t.Fatalf("POST follow-up: %d %v", status, followUp)
	}
	_, list := call(t, http.MethodGet, base+"/applications", nil)
	item := list["items"].([]any)[0].(map[string]any)
	if item["status"] != "applied" || item["remind_on"] != nil || len(item["follow_ups"].([]any)) != 1 || item["updated_at"] == reminded["updated_at"] {
		t.Fatalf("a follow-up clears the reminder and moves updated_at: %v", item)
	}
	for _, tc := range []struct {
		method, path string
		payload      any
		field        string
	}{
		{http.MethodPost, followUps, map[string]any{"channel": "fax"}, "channel"},
		{http.MethodPost, followUps, map[string]any{"channel": "email", "sent_at": "2026-12-01T09:00:00"}, "sent_at"},
		{http.MethodPut, remind, map[string]any{"remind_on": "2026-02-30"}, "remind_on"},
		{http.MethodDelete, followUps + "/nope", nil, "id"},
	} {
		if status, body := call(t, tc.method, tc.path, tc.payload); status != http.StatusUnprocessableEntity || details(body)["field"] != tc.field {
			t.Fatalf("%s %s: %d %v", tc.method, tc.path, status, body)
		}
	}
	call(t, http.MethodPut, remind, map[string]any{"remind_on": tomorrow})
	if _, closed := call(t, http.MethodPut, job, map[string]any{"status": "closed", "outcome": "no_reply"}); closed["remind_on"] != nil {
		t.Fatalf("closing clears the reminder: %v", closed)
	}
	followUpURL := followUps + "/" + followUp["id"].(string)
	if status, _ := call(t, http.MethodDelete, followUpURL, nil); status != http.StatusNoContent {
		t.Fatalf("DELETE follow-up: %d", status)
	}
	if status, _ := call(t, http.MethodDelete, followUpURL, nil); status != http.StatusNotFound {
		t.Fatalf("DELETE follow-up again: %d", status)
	}
	if status, _ := call(t, http.MethodDelete, job, nil); status != http.StatusNoContent {
		t.Fatalf("DELETE application: %d", status)
	}
}
