package eval

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"cv/internal/claude"
	"cv/internal/cvdoc"
	"cv/internal/grounding"
	"cv/internal/models"
)

// The job analysis (grounding.AnalyzeSystem) run on a provider and kept per job, so a run that stops resumes, and a
// run is measured against another's: the plan to read ads with the local model (docs/plans/2026-12-02-local-llm.md,
// phase 4) holds it to Claude's reading of the same ads.

// AnalysisResult is what one provider answered for a job: its analysis, or why it gave none.
type AnalysisResult struct {
	JobID  string          `json:"job_id"`
	Title  string          `json:"title"`
	Output json.RawMessage `json:"output,omitempty"`
	Error  string          `json:"error,omitempty"`
	Millis int64           `json:"millis"`
}

// LoadJobs reads a JSON list of jobs as the jobs service sends them.
func LoadJobs(path string) ([]models.Job, error) {
	var jobs []models.Job
	if err := readJSON(path, &jobs); err != nil {
		return nil, err
	}
	return jobs, nil
}

func analysisFile(dir string, job models.Job) string {
	return filepath.Join(dir, job.ID.String()+".json")
}

// LoadAnalyses reads the results kept in dir, by job id; a folder that does not exist has none.
func LoadAnalyses(dir string) (map[string]AnalysisResult, error) {
	results := map[string]AnalysisResult{}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		var result AnalysisResult
		if err := readJSON(file, &result); err != nil {
			return nil, err
		}
		results[result.JobID] = result
	}
	return results, nil
}

func keepAnalysis(dir string, job models.Job, result AnalysisResult) error {
	raw, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(analysisFile(dir, job), append(raw, '\n'), 0o644)
}

// ErrUnavailable is a provider that cannot be asked now: the run stops, and a later one resumes.
var ErrUnavailable = errors.New("eval: the provider is unavailable")

// Analyze runs the analysis of each job not already kept in dir, one at a time, on provider and model ("" for the
// service's defaults), and keeps each result. A job it answers nothing for is a result with its error; a provider that
// is off (the agents service says no model, no token or a usage limit) stops the run with ErrUnavailable, keeping
// nothing for the job it stopped at.
func Analyze(ctx context.Context, m Model, provider, model string, jobs []models.Job, dir string) error {
	done, err := LoadAnalyses(dir)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		// A job it answered is kept; one it failed for is asked again.
		if kept, ok := done[job.ID.String()]; ok && kept.Error == "" && len(kept.Output) > 0 {
			continue
		}
		started := time.Now()
		raw, err := m.Run(ctx, claude.Request{Task: "analyze", System: grounding.AnalyzeSystem, Schema: grounding.AnalyzeSchema(),
			Prompt: grounding.AnalysisPrompt(cvdoc.ReadJob(job)), Provider: provider, Model: model})
		result := AnalysisResult{JobID: job.ID.String(), Title: job.Title, Output: raw, Millis: time.Since(started).Milliseconds()}
		if err != nil {
			var limit *claude.LimitError
			if errors.Is(err, claude.ErrNoToken) || errors.Is(err, claude.ErrLoginNeeded) || errors.Is(err, claude.ErrLocalUnavailable) || errors.As(err, &limit) || ctx.Err() != nil {
				return fmt.Errorf("%w: %v", ErrUnavailable, err)
			}
			result.Error = err.Error()
		}
		if err := keepAnalysis(dir, job, result); err != nil {
			return err
		}
	}
	return nil
}

// AnalysisScore is how far one run's analyses are from another's, over the jobs both read.
type AnalysisScore struct {
	Jobs   int
	Failed int
	// SameImportance is the share of the requirement names both have that carry the same importance (must or nice).
	SameImportance counts
	// Top3 is the share of the reference's three most important duties that the run also has among its three, and
	// Seniority the share of jobs whose seniority sentence names the same level (junior, mid, senior or lead).
	Top3, Seniority counts
	// Ungrounded counts the requirement names the ad's own text does not contain, in this run and in the reference.
	Ungrounded, UngroundedRef counts
	Millis                    int64
}

// counts is a hit count out of a total: the share is hits over total.
type counts struct{ Hits, Total int }

func (c counts) Share() float64 {
	if c.Total == 0 {
		return 1
	}
	return float64(c.Hits) / float64(c.Total)
}

// F1 counts the items of a run and of a reference and how many of each the other has: the precision is the share of the
// run's items the reference has, the recall the share of the reference's the run has, and the value their harmonic mean.
type F1 struct{ GotHits, WantHits, Got, Want int }

func (f F1) Precision() float64 {
	if f.Got == 0 {
		return 1
	}
	return float64(f.GotHits) / float64(f.Got)
}

func (f F1) Recall() float64 {
	if f.Want == 0 {
		return 1
	}
	return float64(f.WantHits) / float64(f.Want)
}

func (f F1) Value() float64 {
	precision, recall := f.Precision(), f.Recall()
	if precision+recall == 0 {
		return 0
	}
	return 2 * precision * recall / (precision + recall)
}

// AnalysisReport is a run measured against a reference.
type AnalysisReport struct {
	AnalysisScore
	Requirements, Duty, Term, Word F1
}

var plain = strings.NewReplacer("ă", "a", "â", "a", "î", "i", "ș", "s", "ş", "s", "ț", "t", "ţ", "t")

// words folds a name to its words, so "CI/CD" and "ci cd" are one name.
func words(name string) string {
	folded := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '+' || r == '#' {
			return r
		}
		return ' '
	}, plain.Replace(strings.ToLower(name)))
	return " " + strings.Join(strings.Fields(folded), " ") + " "
}

// sameName is whether two names are one: equal, one the whole words of the other, or, for names of three words or
// more, at least half their words shared.
func sameName(a, b string) bool {
	wa, wb := words(a), words(b)
	if wa == wb || strings.Contains(wa, wb) || strings.Contains(wb, wa) {
		return true
	}
	ta, tb := strings.Fields(wa), strings.Fields(wb)
	if len(ta) < 3 && len(tb) < 3 {
		return false
	}
	set := map[string]bool{}
	shared := 0
	for _, word := range ta {
		if !set[word] && slices.Contains(tb, word) {
			shared++
		}
		set[word] = true
	}
	for _, word := range tb {
		set[word] = true
	}
	return float64(shared)/float64(len(set)) >= 0.5
}

func names(items []string) []string {
	var out []string
	for _, item := range items {
		if strings.TrimSpace(item) != "" {
			out = append(out, item)
		}
	}
	return out
}

// match counts the items of got that some item of want matches, and the items of want that some item of got matches.
func match(got, want []string) (gotHits, wantHits int) {
	for _, g := range got {
		if slices.ContainsFunc(want, func(w string) bool { return sameName(g, w) }) {
			gotHits++
		}
	}
	for _, w := range want {
		if slices.ContainsFunc(got, func(g string) bool { return sameName(g, w) }) {
			wantHits++
		}
	}
	return gotHits, wantHits
}

func requirementNames(a grounding.Analysis) []string {
	out := make([]string, len(a.Requirements))
	for i, requirement := range a.Requirements {
		out[i] = requirement.Name
	}
	return names(out)
}

func adWords(a grounding.Analysis) []string {
	var out []string
	for _, priority := range a.Priorities {
		out = append(out, priority.AdWords...)
	}
	return names(out)
}

// adText is the ad as the analysis reads it, to see whether a name is in it.
func adText(job models.Job) string {
	parts := []string{job.Title, job.About, job.AboutCompany, job.Product}
	parts = append(parts, job.Responsibilities...)
	parts = append(parts, job.Qualifications...)
	parts = append(parts, job.Bonuses...)
	parts = append(parts, job.MustHave...)
	parts = append(parts, job.NiceToHave...)
	return words(strings.Join(parts, " "))
}

// inAd is whether a name is in the ad: its words together, or each word by itself ("CI/CD" is in an ad that says
// "CI and CD pipelines").
func inAd(name, ad string) bool {
	wanted := words(name)
	if strings.Contains(ad, wanted) {
		return true
	}
	fields := strings.Fields(wanted)
	return len(fields) > 0 && !slices.ContainsFunc(fields, func(word string) bool { return !strings.Contains(ad, " "+word+" ") })
}

func top(indexes []int, n int) []int { return indexes[:min(n, len(indexes))] }

// CompareAnalyses measures got against ref over the jobs, counting each pair of analyses both parsed. A job either
// has no analysis for is counted in Failed and left out of the rest.
func CompareAnalyses(jobs []models.Job, ref, got map[string]AnalysisResult) AnalysisReport {
	var report AnalysisReport
	var millis int64
	for _, job := range jobs {
		id := job.ID.String()
		read := cvdoc.ReadJob(job)
		a, errA := parse(ref[id], read)
		b, errB := parse(got[id], read)
		if errA != nil || errB != nil {
			report.Failed++
			continue
		}
		report.Jobs++
		millis += got[id].Millis
		ad := adText(job)

		gotNames, refNames := requirementNames(b), requirementNames(a)
		gotHits, wantHits := match(gotNames, refNames)
		report.Requirements.GotHits += gotHits
		report.Requirements.WantHits += wantHits
		report.Requirements.Got += len(gotNames)
		report.Requirements.Want += len(refNames)
		for _, requirement := range b.Requirements {
			for _, other := range a.Requirements {
				if sameName(requirement.Name, other.Name) {
					report.SameImportance.Total++
					if requirement.Importance == other.Importance {
						report.SameImportance.Hits++
					}
					break
				}
			}
		}
		for _, name := range gotNames {
			report.Ungrounded.Total++
			if !inAd(name, ad) {
				report.Ungrounded.Hits++
			}
		}
		for _, name := range refNames {
			report.UngroundedRef.Total++
			if !inAd(name, ad) {
				report.UngroundedRef.Hits++
			}
		}

		refDuties, gotDuties := a.Indexes(), b.Indexes()
		for _, index := range gotDuties {
			if slices.Contains(refDuties, index) {
				report.Duty.GotHits++
			}
		}
		for _, index := range refDuties {
			if slices.Contains(gotDuties, index) {
				report.Duty.WantHits++
			}
		}
		report.Duty.Got += len(gotDuties)
		report.Duty.Want += len(refDuties)
		for _, index := range top(refDuties, 3) {
			report.Top3.Total++
			if slices.Contains(top(gotDuties, 3), index) {
				report.Top3.Hits++
			}
		}

		gotTerms, refTerms := names(b.Terms), names(a.Terms)
		gotHits, wantHits = match(gotTerms, refTerms)
		report.Term.GotHits += gotHits
		report.Term.WantHits += wantHits
		report.Term.Got += len(gotTerms)
		report.Term.Want += len(refTerms)

		gotWords, refWords := adWords(b), adWords(a)
		gotHits, wantHits = match(gotWords, refWords)
		report.Word.GotHits += gotHits
		report.Word.WantHits += wantHits
		report.Word.Got += len(gotWords)
		report.Word.Want += len(refWords)

		report.Seniority.Total++
		if levelIn(a.Seniority) == levelIn(b.Seniority) {
			report.Seniority.Hits++
		}
	}
	if report.Jobs > 0 {
		report.Millis = millis / int64(report.Jobs)
	}
	return report
}

var levelWords = []struct{ word, level string }{
	{"intern", "junior"}, {"entry", "junior"}, {"junior", "junior"}, {"mid", "mid"}, {"senior", "senior"},
	{"lead", "lead"}, {"principal", "lead"}, {"staff", "lead"},
}

// levelIn is the level a seniority sentence names, the first it mentions ("Mid-to-senior: 4+ years" is mid): junior,
// mid, senior or lead; "" for one that names none.
func levelIn(sentence string) string {
	lower := strings.ToLower(sentence)
	best, at := "", len(lower)
	for _, entry := range levelWords {
		if index := strings.Index(lower, entry.word); index >= 0 && index < at {
			best, at = entry.level, index
		}
	}
	return best
}

func parse(result AnalysisResult, job cvdoc.Job) (grounding.Analysis, error) {
	if result.Error != "" || len(result.Output) == 0 {
		return grounding.Analysis{}, errors.New("no analysis")
	}
	return grounding.ParseAnalysis(result.Output, job)
}

// AnalysisTable is a report as a table.
func AnalysisTable(name string, r AnalysisReport) string {
	return fmt.Sprintf("%-18s jobs %3d  failed %2d | requirements P %.2f R %.2f F1 %.2f, importance %.2f | duties F1 %.2f, top3 %.2f | "+
		"terms F1 %.2f, priority words F1 %.2f | seniority %.2f | not in the ad %.2f (reference %.2f) | %.1fs\n",
		name, r.Jobs, r.Failed, r.Requirements.Precision(), r.Requirements.Recall(), r.Requirements.Value(), r.SameImportance.Share(),
		r.Duty.Value(), r.Top3.Share(), r.Term.Value(), r.Word.Value(), r.Seniority.Share(), r.Ungrounded.Share(), r.UngroundedRef.Share(), float64(r.Millis)/1000)
}

// AnalysisMisses lists, for at most n jobs, the requirements the run missed and the ones it added that the reference
// lacks, for a person to read.
func AnalysisMisses(jobs []models.Job, ref, got map[string]AnalysisResult, n int) []string {
	var lines []string
	for _, job := range jobs {
		id := job.ID.String()
		read := cvdoc.ReadJob(job)
		a, errA := parse(ref[id], read)
		b, errB := parse(got[id], read)
		if errA != nil || errB != nil {
			continue
		}
		refNames, gotNames := requirementNames(a), requirementNames(b)
		var missed, added []string
		for _, name := range refNames {
			if !slices.ContainsFunc(gotNames, func(other string) bool { return sameName(name, other) }) {
				missed = append(missed, name)
			}
		}
		for _, name := range gotNames {
			if !slices.ContainsFunc(refNames, func(other string) bool { return sameName(name, other) }) {
				added = append(added, name)
			}
		}
		if len(missed) > 0 || len(added) > 0 {
			lines = append(lines, fmt.Sprintf("%s: missed [%s] added [%s]", job.Title, strings.Join(missed, "; "), strings.Join(added, "; ")))
		}
	}
	return lines[:min(len(lines), n)]
}

// AnalysisSummary is how many results a run kept, how many are failures, and the mean time of the others.
func AnalysisSummary(results map[string]AnalysisResult) string {
	failed, millis, answered := 0, int64(0), 0
	for _, result := range results {
		if result.Error != "" || len(result.Output) == 0 {
			failed++
			continue
		}
		answered++
		millis += result.Millis
	}
	mean := 0.0
	if answered > 0 {
		mean = float64(millis) / float64(answered) / 1000
	}
	return fmt.Sprintf("%d kept, %d failed, %.1fs a job", len(results), failed, mean)
}
