package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"cv/internal/claude"
	"cv/internal/grounding"
	"cv/internal/models"
	"cv/internal/writer"
)

func requirementNames(analysis grounding.Analysis) []string {
	names := []string{}
	for _, requirement := range analysis.Requirements {
		names = append(names, requirement.Name)
	}
	return names
}

func TestRequirementsKeepOnlyWhatTheAdQuotes(t *testing.T) {
	job := engineJob(t, 0)
	job.About += " Cunoștințe solide de Excel."
	raw := json.RawMessage(`{"role":"r","requirements":[
{"name":"Terraform","importance":"must","quote":"develop and MAINTAIN  terraform\nmodules"},
{"name":"Excel","importance":"must","quote":"cunostinte solide de excel"},
{"name":"Python","importance":"nice","quote":"Python"},
{"name":"Kubernetes","importance":"must","quote":"Kubernetes clusters"},
{"name":"Snow","importance":"nice","quote":"Snow"},
{"name":"SQL","importance":"must","quote":""},
{"name":"A","importance":"must","quote":"a"},
{"name":"Go","importance":"must"}]}`)
	analysis, err := grounding.ParseAnalysis(raw, job)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, requirementNames(analysis), []string{"Terraform", "Excel", "Python"})
	equal(t, analysis.Dropped, 5)

	read, _ := grounding.ReadAnalysis(raw, job)
	equal(t, len(read.Requirements), 8)
	equal(t, read.Dropped, 0)
}

func TestAKeptAnalysisIsCheckedOnlySinceQuotesWereAskedFor(t *testing.T) {
	job := engineJob(t, 0)
	unquoted := `"requirements":[{"name":"Terraform","importance":"must"},{"name":"Rust","importance":"nice"}]`
	before, _ := grounding.ParseAnalysis(json.RawMessage(`{"version":1,"role":"r",`+unquoted+`}`), job)
	equal(t, requirementNames(before), []string{"Terraform", "Rust"})
	equal(t, before.Final(), true)

	since, _ := grounding.ParseAnalysis(json.RawMessage(`{"version":2,"role":"r",`+unquoted+`}`), job)
	equal(t, len(since.Requirements), 0)
	equal(t, since.Dropped, 2)
	equal(t, since.Final(), true)
	_, _, ok := since.Split()
	equal(t, ok, false)

	fresh, _ := grounding.ParseAnalysis(json.RawMessage(`{"role":"r",`+unquoted+`}`), job)
	equal(t, fresh.Dropped, 2)

	long := strings.Repeat("x", grounding.MaxRequirementName+1)
	sent := grounding.Analysis{Requirements: []grounding.Requirement{{Name: "Terraform", Importance: "must"}, {Name: long, Importance: "must"}}}
	must, _, _ := sent.Split()
	equal(t, must, []string{"Terraform"})
	if _, err := grounding.ParseAnalysis(json.RawMessage(`"no"`), job); err == nil {
		t.Fatal("an answer that is not an object is unreadable")
	}
}

func TestTheQuoteFoldIgnoresCaseMarksAndPunctuation(t *testing.T) {
	equal(t, grounding.FoldQuote("  Șef de echipă — CI/CD,\tTerraform! "), "sef de echipa ci cd terraform")
	equal(t, grounding.FoldQuote(""), "")
	job := engineJob(t, 0)
	job.Product = "products"
	text := grounding.AdText(job)
	equal(t, grounding.FoldQuote(text) != "", true)
	job.Product = "Knowledge Platform"
	equal(t, len(grounding.AdText(job)) > len(text), true)
}

// recordedRequirements records the requirements the writer sends back to the jobs service.
type recordedRequirements struct {
	mu   sync.Mutex
	sent map[uuid.UUID][2][]string
}

func (r *recordedRequirements) SetRequirements(_ context.Context, jobID uuid.UUID, must, nice []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sent == nil {
		r.sent = map[uuid.UUID][2][]string{}
	}
	r.sent[jobID] = [2][]string{must, nice}
	return nil
}

func TestReadingAnAdSaysWhatItKeptAndDropped(t *testing.T) {
	job := catalogJob(t, 0)
	jobs := &recordedRequirements{}
	model := &fakeModel{replies: []modelReply{{output: analysisOutput}}}
	reading, err := writer.New(model).KeepRequirements(jobs).ReadAd(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, [2]int{reading.Kept, reading.Dropped}, [2]int{2, 0})
	equal(t, jobs.sent[job.ID], [2][]string{{"Terraform"}, {"Python"}})

	unquoted := json.RawMessage(`{"role":"r","requirements":[{"name":"Kubernetes","importance":"must","quote":"Kubernetes clusters"},{"name":"Rust","importance":"nice"}]}`)
	none := &recordedRequirements{}
	reading, err = writer.New(&fakeModel{replies: []modelReply{{output: unquoted}}}).KeepRequirements(none).ReadAd(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, [2]int{reading.Kept, reading.Dropped}, [2]int{0, 2})
	equal(t, len(none.sent), 0)

	if _, err := writer.New(nil).ReadAd(context.Background(), job); !errors.Is(err, writer.ErrNoAnalysis) {
		t.Fatalf("no Claude: %v", err)
	}
	if _, err := writer.New(&fakeModel{replies: []modelReply{{err: errors.New("down")}}}).ReadAd(context.Background(), job); !errors.Is(err, writer.ErrNoAnalysis) {
		t.Fatalf("a failed run: %v", err)
	}
	if _, err := writer.New(&fakeModel{replies: []modelReply{{err: claude.ErrLoginNeeded}}}).ReadAd(context.Background(), job); !errors.Is(err, models.ErrClaudeUnavailable) {
		t.Fatalf("a dead login is no failed read: %v", err)
	}
	if _, err := writer.New(&fakeModel{replies: []modelReply{{err: errors.New("down")}}}).ReadAd(context.Background(), job); errors.Is(err, models.ErrClaudeUnavailable) {
		t.Fatalf("a failed run is a failed read: %v", err)
	}
}
