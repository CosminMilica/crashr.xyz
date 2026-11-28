package unit_test

import (
	"net/http"
	"testing"

	"profile/internal/data/repositories"
	"profile/internal/identity"
	"profile/tests/testutil"
)

func TestAnEntryPastTheLimitIsRefusedWithTheLimit(t *testing.T) {
	repo := newMemoryProfiles()
	repo.fail = repositories.TooManyEntries(repositories.MaxLanguages)
	dev := identity.Dev()
	status, body := testutil.Do(t, profilesHandler(repo, &dev), http.MethodPost, mePath+"/languages", map[string]any{"name": "English", "level": "C1"})
	envelope, _ := body["error"].(map[string]any)
	context, _ := envelope["context"].(map[string]any)
	if status != http.StatusConflict || envelope["code"] != "CONSTRAINT_VIOLATION" || context["reason"] != "too_many_entries" ||
		context["limit"] != float64(repositories.MaxLanguages) {
		t.Fatalf("over the limit: %d %v", status, body)
	}
}
