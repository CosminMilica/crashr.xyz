package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"cv/internal/claude"
	"cv/internal/eval"
	"cv/internal/grounding"
	"cv/internal/models"
)

// analysisModel answers each prompt with the analysis a test sets for the job its prompt names, or an error.
type analysisModel struct {
	answers map[string]string
	err     map[string]error
	asked   []claude.Request
}

func (m *analysisModel) Run(_ context.Context, req claude.Request) (json.RawMessage, error) {
	m.asked = append(m.asked, req)
	for title, err := range m.err {
		if strings.Contains(req.Prompt, title) {
			return nil, err
		}
	}
	for title, answer := range m.answers {
		if strings.Contains(req.Prompt, title) {
			return json.RawMessage(answer), nil
		}
	}
	return nil, errors.New("no answer")
}

func analysisJobs() []models.Job {
	lines := []string{"Run the clusters", "Write pipelines", "Be on call", "Mentor juniors", "Plan the budget"}
	return []models.Job{
		{ID: uuid.MustParse("00000000-0000-4000-8000-0000000000a1"), Title: "Platform Engineer Alpha", Company: "Acme", Responsibilities: lines,
			About: "We run Python and Docker on Kubernetes.", Qualifications: []string{"Python"}, MustHave: []string{"Python"}},
		{ID: uuid.MustParse("00000000-0000-4000-8000-0000000000a2"), Title: "Platform Engineer Beta", Company: "Acme", Responsibilities: lines},
		{ID: uuid.MustParse("00000000-0000-4000-8000-0000000000a3"), Title: "Platform Engineer Gamma", Company: "Acme", Responsibilities: lines},
	}
}

func analysis(reqs string, duties []int, terms, words string, seniority string) string {
	parts := []string{}
	for _, index := range duties {
		parts = append(parts, `{"index":`+string(rune('0'+index))+`,"theme":"t"}`)
	}
	return `{"requirements":[` + reqs + `],"role":"r","context":"c","priorities":[{"theme":"p","ad_words":[` + words + `],"why":"w"}],` +
		`"responsibilities":[` + strings.Join(parts, ",") + `],"traits":[],"terms":[` + terms + `],"seniority":"` + seniority + `"}`
}

func TestAnalyzeKeepsEachJobAndAsksAgainOnlyForTheFailedOnes(t *testing.T) {
	jobs := analysisJobs()
	dir := filepath.Join(t.TempDir(), "run")
	good := analysis(`{"name":"Python","importance":"must"}`, []int{0}, `"Python"`, `"Python"`, "mid")
	model := &analysisModel{answers: map[string]string{"Alpha": good, "Beta": good}}

	if err := eval.Analyze(context.Background(), model, "local", "fast-alt", jobs, dir); err != nil {
		t.Fatal(err)
	}
	equal(t, len(model.asked), 3)
	first := model.asked[0]
	equal(t, []string{first.Task, first.Provider, first.Model, first.System, first.Schema}, []string{"analyze", "local", "fast-alt", grounding.AnalyzeSystem, grounding.AnalyzeSchema()})
	if !strings.Contains(first.Prompt, "Platform Engineer Alpha") {
		t.Errorf("the prompt is the ad as the analysis reads it: %s", first.Prompt)
	}
	kept, err := eval.LoadAnalyses(dir)
	if err != nil || len(kept) != 3 {
		t.Fatalf("kept: %v %v", kept, err)
	}
	if kept[jobs[2].ID.String()].Error == "" || kept[jobs[0].ID.String()].Error != "" || len(kept[jobs[0].ID.String()].Output) == 0 {
		t.Errorf("a job with no answer keeps its error, the others their analysis: %+v", kept)
	}
	if summary := eval.AnalysisSummary(kept); !strings.HasPrefix(summary, "3 kept, 1 failed") {
		t.Errorf("summary: %q", summary)
	}

	// Run again: the two answered are kept, the failed one is asked for once more.
	model.asked = nil
	model.answers["Gamma"] = good
	if err := eval.Analyze(context.Background(), model, "local", "fast-alt", jobs, dir); err != nil {
		t.Fatal(err)
	}
	equal(t, len(model.asked), 1)
	if !strings.Contains(model.asked[0].Prompt, "Gamma") {
		t.Errorf("only the failed job is asked again: %s", model.asked[0].Prompt)
	}
}

func TestAnalyzeStopsWhenTheProviderCannotAnswerNow(t *testing.T) {
	for name, cause := range map[string]error{
		"local model off": claude.ErrLocalUnavailable,
		"no token":        claude.ErrNoToken,
		"login":           claude.ErrLoginNeeded,
		"usage limit":     &claude.LimitError{Until: time.Now()},
	} {
		jobs := analysisJobs()
		dir := t.TempDir()
		good := analysis(`{"name":"Python","importance":"must"}`, []int{0}, "", "", "mid")
		model := &analysisModel{answers: map[string]string{"Alpha": good}, err: map[string]error{"Beta": cause}}
		err := eval.Analyze(context.Background(), model, "local", "", jobs, dir)
		if !errors.Is(err, eval.ErrUnavailable) {
			t.Errorf("%s: %v", name, err)
		}
		kept, _ := eval.LoadAnalyses(dir)
		if len(kept) != 1 || len(model.asked) != 2 {
			t.Errorf("%s: the first job is kept and nothing for the one it stopped at: %d kept, %d asked", name, len(kept), len(model.asked))
		}
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := eval.Analyze(cancelled, &analysisModel{err: map[string]error{"Alpha": errors.New("cut")}}, "", "", analysisJobs(), t.TempDir()); !errors.Is(err, eval.ErrUnavailable) {
		t.Errorf("a cancelled run: %v", err)
	}
	if err := eval.Analyze(context.Background(), &analysisModel{}, "", "", analysisJobs(), filepath.Join(t.TempDir(), "file", "run")); err != nil {
		t.Logf("a folder that can be made: %v", err)
	}
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(blocked, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := eval.Analyze(context.Background(), &analysisModel{}, "", "", analysisJobs(), filepath.Join(blocked, "run")); err == nil {
		t.Error("a results folder that cannot be made is an error")
	}
}

func TestCompareAnalysesMeasuresARunAgainstAReference(t *testing.T) {
	jobs := analysisJobs()[:3]
	ref := map[string]eval.AnalysisResult{}
	got := map[string]eval.AnalysisResult{}
	raw := func(s string) json.RawMessage { return json.RawMessage(s) }
	// Job 1: the run has Python and Docker, the reference Python, Docker and Kubernetes; Docker differs in importance;
	// the run names Terraform, which the ad does not.
	ref[jobs[0].ID.String()] = eval.AnalysisResult{JobID: jobs[0].ID.String(), Output: raw(analysis(
		`{"name":"Python","importance":"must"},{"name":"Docker","importance":"must"},{"name":"Kubernetes","importance":"nice"}`, []int{0, 1, 2}, `"Python","Docker"`, `"Python"`, "senior"))}
	got[jobs[0].ID.String()] = eval.AnalysisResult{JobID: jobs[0].ID.String(), Millis: 2000, Output: raw(analysis(
		`{"name":"python","importance":"must"},{"name":"Docker","importance":"nice"},{"name":"Terraform","importance":"must"}`, []int{0, 2, 3}, `"Python","AWS"`, `"python"`, "Senior"))}
	// Job 2: the run read no analysis.
	ref[jobs[1].ID.String()] = eval.AnalysisResult{JobID: jobs[1].ID.String(), Output: raw(analysis(`{"name":"Go","importance":"must"}`, []int{0}, "", "", "mid"))}
	got[jobs[1].ID.String()] = eval.AnalysisResult{JobID: jobs[1].ID.String(), Error: "no answer"}
	// Job 3: not in the run at all.
	ref[jobs[2].ID.String()] = eval.AnalysisResult{JobID: jobs[2].ID.String(), Output: raw(analysis(`{"name":"Go","importance":"must"}`, []int{0}, "", "", "mid"))}

	report := eval.CompareAnalyses(jobs, ref, got)
	equal(t, []int{report.Jobs, report.Failed}, []int{1, 2})
	equal(t, report.Requirements.Precision(), 2.0/3)
	equal(t, report.Requirements.Recall(), 2.0/3)
	equal(t, report.Requirements.Value(), 2.0/3)
	equal(t, report.SameImportance.Share(), 0.5)
	equal(t, report.Duty.Precision(), 2.0/3)
	equal(t, report.Duty.Recall(), 2.0/3)
	equal(t, report.Top3.Share(), 2.0/3)
	equal(t, report.Term.Precision(), 0.5)
	equal(t, report.Term.Recall(), 0.5)
	equal(t, report.Word.Value(), 1.0)
	equal(t, report.Seniority.Share(), 1.0)
	equal(t, report.Ungrounded.Share(), 1.0/3)
	equal(t, report.UngroundedRef.Share(), 0.0)
	equal(t, report.Millis, int64(2000))
	if table := eval.AnalysisTable("fast-alt", report); !strings.Contains(table, "fast-alt") || !strings.Contains(table, "jobs   1  failed  2") {
		t.Errorf("table: %q", table)
	}

	misses := eval.AnalysisMisses(jobs, ref, got, 5)
	equal(t, len(misses), 1)
	if !strings.Contains(misses[0], "Platform Engineer Alpha: missed [Kubernetes] added [Terraform]") {
		t.Errorf("misses: %v", misses)
	}
	equal(t, len(eval.AnalysisMisses(jobs, ref, got, 0)), 0)

	empty := eval.CompareAnalyses(jobs, ref, map[string]eval.AnalysisResult{})
	equal(t, []int{empty.Jobs, empty.Failed}, []int{0, 3})
	equal(t, empty.Requirements.Value(), 1.0)
	equal(t, eval.F1{Got: 1, Want: 1}.Value(), 0.0)
}

func TestAnalysisSeniorityIsTheLevelTheSentenceNames(t *testing.T) {
	job := analysisJobs()[0]
	id := job.ID.String()
	for sentence, other := range map[string]string{
		"Mid-to-senior individual contributor: 4+ years":        "Mid level: at least 3 years",
		"Intern or student level, no years asked":               "Entry-level: aimed at candidates with little experience",
		"Lead-level: the ad reads Senior Associate":             "Principal engineer, 10+ years",
		"No years are stated. The ad asks for hands-on work.":   "Nothing about level",
		"Senior: 6+ years of professional experience in Python": "SENIOR",
	} {
		ref := map[string]eval.AnalysisResult{id: {JobID: id, Output: json.RawMessage(analysis(`{"name":"Go","importance":"must"}`, nil, "", "", sentence))}}
		got := map[string]eval.AnalysisResult{id: {JobID: id, Output: json.RawMessage(analysis(`{"name":"Go","importance":"must"}`, nil, "", "", other))}}
		if share := eval.CompareAnalyses([]models.Job{job}, ref, got).Seniority.Share(); share != 1 {
			t.Errorf("%q and %q name one level: %v", sentence, other, share)
		}
	}
	ref := map[string]eval.AnalysisResult{id: {JobID: id, Output: json.RawMessage(analysis(`{"name":"Go","importance":"must"}`, nil, "", "", "Senior: 6 years"))}}
	got := map[string]eval.AnalysisResult{id: {JobID: id, Output: json.RawMessage(analysis(`{"name":"Go","importance":"must"}`, nil, "", "", "Junior, little experience"))}}
	if share := eval.CompareAnalyses([]models.Job{job}, ref, got).Seniority.Share(); share != 0 {
		t.Errorf("senior and junior differ: %v", share)
	}
}

func TestAnalysisNamesAreCompared(t *testing.T) {
	ref := map[string]eval.AnalysisResult{}
	got := map[string]eval.AnalysisResult{}
	job := analysisJobs()[0]
	job.About = "We run CI and CD pipelines for Șef de echipă roles, in the Cloud."
	id := job.ID.String()
	ref[id] = eval.AnalysisResult{JobID: id, Output: json.RawMessage(analysis(
		`{"name":"CI/CD","importance":"must"},{"name":"BSc in Computer Science or a related field","importance":"nice"}`, nil, "", "", ""))}
	got[id] = eval.AnalysisResult{JobID: id, Output: json.RawMessage(analysis(
		`{"name":"ci cd","importance":"must"},{"name":"BSc and MSc in Computer Science, Software Engineering or related field","importance":"nice"},{"name":"Sef de echipa","importance":"must"},{"name":"","importance":"must"}`, nil, "", "", ""))}
	report := eval.CompareAnalyses([]models.Job{job}, ref, got)
	// CI/CD matches ci cd, the degree lines share most of their words, and a name with no words is not a name.
	equal(t, report.Requirements.WantHits, 2)
	equal(t, report.Requirements.GotHits, 2)
	equal(t, report.Requirements.Got, 3)
	// Every name the run gives is in the ad, by its words together or one by one.
	equal(t, report.Ungrounded.Hits, 1)
}

func TestLoadingJobsAndKeptAnalysesFailsOnBrokenFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := eval.LoadAnalyses(dir); err == nil {
		t.Error("a kept analysis that is not JSON is an error")
	}
	if kept, err := eval.LoadAnalyses(filepath.Join(dir, "none")); err != nil || len(kept) != 0 {
		t.Errorf("no folder, no analyses: %v %v", kept, err)
	}
	if _, err := eval.LoadJobs(filepath.Join(dir, "bad.json")); err == nil {
		t.Error("jobs that are not JSON are an error")
	}
	jobs, err := eval.LoadJobs("../../eval/analysis/jobs.json")
	if err != nil || len(jobs) != 50 || jobs[0].Title == "" || jobs[0].ID == uuid.Nil {
		t.Errorf("the 50 frozen jobs, whole: %d %v", len(jobs), err)
	}
}
