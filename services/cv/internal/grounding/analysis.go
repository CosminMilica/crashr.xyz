package grounding

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"cv/internal/cvdoc"
	"cv/internal/models"
)

// AnalyzeSystem is the system prompt of the job analysis.
//
//go:embed prompts/analyze-system.md
var AnalyzeSystem string

//go:embed prompts/analyze.schema.json
var analyzeSchema []byte

// ReviewSystem is the system prompt of the review.
//
//go:embed prompts/review-system.md
var ReviewSystem string

//go:embed prompts/review-output.schema.json
var reviewSchema []byte

func compact(raw []byte) string {
	var out bytes.Buffer
	if err := json.Compact(&out, raw); err != nil {
		panic(err)
	}
	return out.String()
}

// AnalyzeSchema is the analysis's JSON schema on one line.
func AnalyzeSchema() string { return compact(analyzeSchema) }

// ReviewSchema is the review's JSON schema on one line.
func ReviewSchema() string { return compact(reviewSchema) }

// Priority is a theme the hire will be judged on.
type Priority struct {
	Theme   string   `json:"theme"`
	AdWords []string `json:"ad_words"`
	Why     string   `json:"why"`
}

// Duty is a real responsibility of the job: an index into its lines.
type Duty struct {
	Index int    `json:"index"`
	Theme string `json:"theme"`
}

// Requirement is a skill the ad asks for, as Claude reads it, with the ad's words that ask for it.
type Requirement struct {
	Name       string `json:"name"`
	Importance string `json:"importance"`
	Quote      string `json:"quote,omitempty"`
}

// Analysis is what a job ad says the company needs (prompts/analyze-system.md).
type Analysis struct {
	Requirements     []Requirement `json:"requirements"`
	Role             string        `json:"role"`
	Context          string        `json:"context"`
	Priorities       []Priority    `json:"priorities"`
	Responsibilities []Duty        `json:"responsibilities"`
	Traits           []string      `json:"traits"`
	Terms            []string      `json:"terms"`
	Seniority        string        `json:"seniority"`
	// Version is the AnalysisVersion an analysis was kept with; 0 for one kept before requirements were read.
	// It stays out of the prompts.
	Version int `json:"-"`
	// Dropped counts the requirements whose quote is not in the ad.
	Dropped int `json:"-"`
}

// AnalysisVersion marks a kept analysis as read with requirements, each quoted from the ad (version 1 had no quotes).
const AnalysisVersion = 2

// requirementsVersion is the first version read with requirements.
const requirementsVersion = 1

// Final reports whether a kept analysis is used as it is: one kept since requirements were read, even with none,
// or an older one that has them. Only an older one without them is read again.
func (a Analysis) Final() bool {
	return a.Version >= requirementsVersion || len(a.Requirements) > 0
}

// Versioned is Claude's analysis as it is kept, marked with AnalysisVersion.
func Versioned(raw json.RawMessage) json.RawMessage {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return raw
	}
	fields["version"] = json.RawMessage(strconv.Itoa(AnalysisVersion))
	marked, err := json.Marshal(fields)
	if err != nil {
		return raw
	}
	return marked
}

type analysisLine struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
}

type analysisMessage struct {
	Title         string         `json:"title"`
	Company       string         `json:"company"`
	Level         string         `json:"level,omitempty"`
	YearsRequired *int           `json:"years_required,omitempty"`
	About         string         `json:"about"`
	AboutCompany  string         `json:"about_company,omitempty"`
	Product       string         `json:"product,omitempty"`
	Lines         []analysisLine `json:"lines"`
	// Qualifications and NiceToHave are the ad's own lines; Requirements are the skills read from it.
	Qualifications []string `json:"qualifications,omitempty"`
	NiceToHave     []string `json:"nice_to_have,omitempty"`
	Requirements   []string `json:"requirements"`
}

// AnalysisPrompt is the job ad as the analysis reads it.
func AnalysisPrompt(job cvdoc.Job) string {
	lines := make([]analysisLine, 0, len(job.Responsibilities))
	for i, line := range job.Responsibilities {
		lines = append(lines, analysisLine{Index: i, Text: line})
	}
	raw, err := json.Marshal(analysisMessage{
		Title: job.Title, Company: job.Company, Level: job.Level, YearsRequired: job.YearsRequired, About: job.About,
		AboutCompany: job.AboutCompany, Product: job.Product, Lines: lines, Qualifications: job.Qualifications,
		NiceToHave: job.Bonuses, Requirements: nonNil(job.Keywords),
	})
	if err != nil {
		panic(err)
	}
	return string(raw)
}

// ParseAnalysis reads the analysis as ReadAnalysis does and keeps only the requirements whose quote is in the job's
// ad: every new analysis, and those kept since quotes were asked for. An analysis kept before is used as it was read.
func ParseAnalysis(raw json.RawMessage, job cvdoc.Job) (Analysis, error) {
	analysis, marked, err := readAnalysis(raw, job)
	if err == nil && (!marked || analysis.Version >= AnalysisVersion) {
		analysis.Requirements, analysis.Dropped = quoted(analysis.Requirements, job)
	}
	return analysis, err
}

// ReadAnalysis reads the analysis as Claude wrote it, dropping only the responsibilities that point past the job's
// lines; the evaluation measures it so.
func ReadAnalysis(raw json.RawMessage, job cvdoc.Job) (Analysis, error) {
	analysis, _, err := readAnalysis(raw, job)
	return analysis, err
}

// readAnalysis reads the analysis and reports whether it carries the version it was kept with.
func readAnalysis(raw json.RawMessage, job cvdoc.Job) (Analysis, bool, error) {
	var analysis Analysis
	if err := json.Unmarshal(raw, &analysis); err != nil {
		return analysis, false, err
	}
	var marker struct {
		Version *int `json:"version"`
	}
	if json.Unmarshal(raw, &marker) == nil && marker.Version != nil {
		analysis.Version = *marker.Version
	}
	duties := []Duty{}
	seen := map[int]bool{}
	for _, duty := range analysis.Responsibilities {
		if duty.Index >= 0 && duty.Index < len(job.Responsibilities) && !seen[duty.Index] {
			seen[duty.Index] = true
			duties = append(duties, duty)
		}
	}
	analysis.Responsibilities = duties
	return analysis, marker.Version != nil, nil
}

// Indexes are the job's real responsibilities, most important first.
func (a Analysis) Indexes() []int {
	indexes := make([]int, 0, len(a.Responsibilities))
	for _, duty := range a.Responsibilities {
		indexes = append(indexes, duty.Index)
	}
	return indexes
}

// MaxRequirementName is the longest requirement the jobs service keeps.
const MaxRequirementName = 60

// Split is the analysis's requirements as must-haves and nice-to-haves, each
// named once and no longer than MaxRequirementName; ok is false when the analysis read none.
func (a Analysis) Split() (must, nice []string, ok bool) {
	must, nice = []string{}, []string{}
	seen := map[string]bool{}
	for _, requirement := range a.Requirements {
		name := strings.TrimSpace(requirement.Name)
		key := strings.ToLower(name)
		if name == "" || seen[key] || utf8.RuneCountInString(name) > MaxRequirementName {
			continue
		}
		seen[key] = true
		if requirement.Importance == "nice" {
			nice = append(nice, name)
		} else {
			must = append(must, name)
		}
	}
	return must, nice, len(must)+len(nice) > 0
}

// Apply is the job with the analysis's requirements in place of the rules' ones.
func (a *Analysis) Apply(job models.Job) models.Job {
	if a == nil {
		return job
	}
	if must, nice, ok := a.Split(); ok {
		job.MustHave, job.NiceToHave = must, nice
	}
	return job
}
