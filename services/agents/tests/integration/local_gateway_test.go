package integration_test

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"

	"agents/internal/local"
)

// TestLocalGatewayHoldsTheModelToTheSchema runs against the real gateway when LOCAL_LLM_URL is set (and
// LOCAL_LLM_KEY_FILE names its key): a title the model cannot place must still come back as one of the allowed
// values, and embeddings must come back as vectors of one size.
func TestLocalGatewayHoldsTheModelToTheSchema(t *testing.T) {
	if os.Getenv("LOCAL_LLM_URL") == "" {
		t.Skip("set LOCAL_LLM_URL (and LOCAL_LLM_KEY_FILE) to run against the local gateway")
	}
	client := local.New(local.ConfigFromEnv())
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if !client.Reachable(ctx) {
		t.Fatal("the gateway does not answer its model list")
	}

	allowed := []string{"backend", "frontend", "data", "devops", "qa", "other"}
	schema := `{"type":"object","properties":{"domain":{"type":"string","enum":["backend","frontend","data","devops","qa","other"]}},"required":["domain"],"additionalProperties":false}`
	for _, title := range []string{"Senior Java Developer", "Contabil sef", "Chef de rang", "Quantum gardener"} {
		output, err := client.Run(ctx, local.Request{System: "Classify the job title into one domain.", Prompt: "Title: " + title, Schema: schema})
		if err != nil {
			t.Fatalf("%q: %v", title, err)
		}
		var answer struct {
			Domain string `json:"domain"`
		}
		if err := json.Unmarshal(output, &answer); err != nil || !slices.Contains(allowed, answer.Domain) {
			t.Errorf("%q: the answer %s is outside the schema (%v)", title, output, err)
		}
		t.Logf("%-24s %s", title, answer.Domain)
	}

	vectors, model, err := client.Embed(ctx, []string{"dezvoltator backend Java", "Java backend developer"})
	if err != nil || len(vectors) != 2 || len(vectors[0]) == 0 || len(vectors[0]) != len(vectors[1]) {
		t.Fatalf("embeddings: %d vectors, %v", len(vectors), err)
	}
	t.Logf("embeddings by %s: %d dimensions", model, len(vectors[0]))
}
