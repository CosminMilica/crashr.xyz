package e2e_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"jobs/tests/testutil"
)

// bearerTenant is the tenant_id claim of the token the calls send.
func bearerTenant(t *testing.T) string {
	t.Helper()
	parts := strings.Split(bearer, ".")
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatal(err)
	}
	return claims["https://forge/tenant_id"].(string)
}

// waitDone polls GET /jobs/batch until the batch is done.
func waitDone(t *testing.T, path string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		status, batch := call(t, http.MethodGet, path, nil)
		if status == http.StatusOK && batch["status"] == "done" {
			return batch
		}
		if time.Now().After(deadline) {
			t.Fatalf("the batch never finished: %d %v", status, batch)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func outcomes(batch map[string]any) string {
	out := []string{}
	for _, raw := range batch["links"].([]any) {
		link := raw.(map[string]any)
		out = append(out, fmt.Sprint(link["status"], ":", link["reason"]))
	}
	return strings.Join(out, " ")
}

func TestLinkBatchesEndToEnd(t *testing.T) {
	schema := testutil.NewSchema(t)
	migrateBinaryOK(t, schema.URL)
	ctx := context.Background()
	var catalogID string
	if err := schema.Admin.QueryRow(ctx, "INSERT INTO "+schema.Name+".jobs (title, company, url, source) "+
		"VALUES ('Data Engineer', 'Northwind Data', 'https://jobs.example.com/data', 'catalog') RETURNING id::text").Scan(&catalogID); err != nil {
		t.Fatal(err)
	}
	person := asPerson(t, schema)
	tenant, left := bearerTenant(t), uuid.NewString()
	if _, err := schema.Admin.Exec(ctx, "INSERT INTO "+schema.Name+".link_batches (customer_id, subject, id) VALUES ($1, 'person', $2)",
		tenant, left); err != nil {
		t.Fatal(err)
	}
	if _, err := schema.Admin.Exec(ctx, "INSERT INTO "+schema.Name+".batch_links (customer_id, batch_id, position, url, status) VALUES "+
		"($1, $2, 0, 'https://www.linkedin.com/jobs/view/1', 'reading'), ($1, $2, 1, 'https://jobs.example.com/data/', 'queued')",
		tenant, left); err != nil {
		t.Fatal(err)
	}
	batchPath := startServerWith(t, person) + "/jobs/batch"

	resumed := waitDone(t, batchPath)
	if resumed["id"] != left || outcomes(resumed) != "failed:login_required exists:<nil>" ||
		resumed["links"].([]any)[1].(map[string]any)["job_id"] != catalogID || resumed["finished_at"] == nil {
		t.Fatalf("a restart reads the batch a stopped service left: %v", resumed)
	}
	if status, body := call(t, http.MethodPost, batchPath, map[string]any{"urls": []string{"https://jobs.example.com/a", " ", "not a link"}}); status != http.StatusUnprocessableEntity ||
		testutil.ErrorCode(body) != "VALIDATION_FAILED" || fmt.Sprint(body["error"].(map[string]any)["context"]) != "map[field:urls index:2]" {
		t.Fatalf("a bad link: %d %v", status, body)
	}
	status, started := call(t, http.MethodPost, batchPath, map[string]any{"urls": []string{"https://jobs.example.com/data#apply",
		"http://127.0.0.1:1/job", "https://www.linkedin.com/jobs/view/2", "http://127.0.0.1:1/job/"}})
	if status != http.StatusAccepted || started["id"] == left || len(started["links"].([]any)) != 3 {
		t.Fatalf("started: %d %v", status, started)
	}
	done := waitDone(t, batchPath)
	counts := done["counts"].(map[string]any)
	if outcomes(done) != "exists:<nil> failed:blocked_address failed:login_required" || counts["exists"] != 1.0 || counts["failed"] != 2.0 {
		t.Fatalf("done: %v", done)
	}
	if status, _ := call(t, http.MethodDelete, batchPath, nil); status != http.StatusNoContent {
		t.Fatalf("clear: %d", status)
	}
	if status, body := call(t, http.MethodGet, batchPath, nil); status != http.StatusNotFound || testutil.ErrorCode(body) != "NOT_FOUND" {
		t.Fatalf("cleared: %d %v", status, body)
	}
	if status, _ := call(t, http.MethodDelete, batchPath, nil); status != http.StatusNoContent {
		t.Fatalf("clearing nothing: %d", status)
	}
}
