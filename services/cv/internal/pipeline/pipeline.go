// Package pipeline writes a CV in small steps (docs/plans/2026-11-29-cv-pipeline-v2.md): a plan that decides the
// angle and what not to claim, a summary and one call per role or project written from that plan, a repair of the
// sentences code refuses or flags, a hiring manager's review, and the skills chosen by code. Its answer is a grounding.Answer, so the checks and the assembly stay those of grounding.
package pipeline

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"cv/internal/claude"
	"cv/internal/cvdoc"
	"cv/internal/grounding"
	"cv/internal/models"
)

// Name is the pipeline's name in CV_PIPELINE and in a trace.
const Name = "v2"

// MaxParallel is how many roles and projects are written at once.
const MaxParallel = 3

// ErrNoAnswer is a step Claude gave no usable answer for. Ask returns any other error when Claude cannot write now.
var ErrNoAnswer = errors.New("pipeline: no usable answer")

// Ask asks Claude for one step: read accepts or refuses an answer. It retries a refused answer and returns
// ErrNoAnswer when none was accepted, or another error when Claude cannot write now.
type Ask func(ctx context.Context, step string, request claude.Request, read func(json.RawMessage) error) error

// Input is what one CV is written from.
type Input struct {
	Catalogue grounding.Catalogue
	Job       cvdoc.Job
	Request   models.CvRequest
	Analysis  *grounding.Analysis
	// Skills are the person's own skills list, the only skills the CV lists.
	Skills []string
}

// Step is one step of a trace: what it answered, or why it did not.
type Step struct {
	Name    string          `json:"name"`
	Seconds float64         `json:"seconds"`
	Output  json.RawMessage `json:"output,omitempty"`
	Error   string          `json:"error,omitempty"`
}

// Trace is every step of one CV, in the order they finished.
type Trace struct {
	Pipeline string `json:"pipeline"`
	Steps    []Step `json:"steps"`
	mu       sync.Mutex
}

func (t *Trace) add(step Step) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Steps = append(t.Steps, step)
}

// JSON is the trace as it is kept with the CV.
func (t *Trace) JSON() json.RawMessage {
	t.mu.Lock()
	defer t.mu.Unlock()
	raw, err := json.Marshal(struct {
		Pipeline string `json:"pipeline"`
		Steps    []Step `json:"steps"`
	}{t.Pipeline, t.Steps})
	if err != nil {
		panic(err)
	}
	return raw
}

//go:embed prompts/shared.md
var shared string

//go:embed prompts/plan.md
var planSystem string

//go:embed prompts/summary.md
var summarySystem string

//go:embed prompts/entry.md
var entrySystem string

//go:embed prompts/plan.schema.json
var planSchema []byte

//go:embed prompts/summary.schema.json
var summarySchema []byte

//go:embed prompts/entry.schema.json
var entrySchema []byte

// system is a step's own rules followed by the rules every step shares.
func system(own string) string {
	return grounding.WithSummaryRules(own) + strings.Replace(shared, "{{stock_words}}", cvdoc.Quoted(cvdoc.StockWords), 1)
}

func compact(raw []byte) string {
	var out bytes.Buffer
	if err := json.Compact(&out, raw); err != nil {
		panic(err)
	}
	return out.String()
}

// message is a step's message, with the claims the person refused when there are any.
func message(in Input, fields map[string]any) string {
	if len(in.Catalogue.Refused) > 0 {
		fields["refused"] = in.Catalogue.Refused
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

// Write writes the CV of in. It fails only when the plan cannot be made or Claude cannot write now; a summary or an
// entry with no usable answer is left out, and the assembly keeps the rules' text for it.
func Write(ctx context.Context, ask Ask, in Input) (grounding.Answer, *Trace, error) {
	trace := &Trace{Pipeline: Name, Steps: []Step{}}
	plan, err := makePlan(ctx, ask, in, trace)
	if err != nil {
		return grounding.Answer{}, trace, err
	}
	answer := grounding.Answer{Plan: plan, Summary: []grounding.Sentence{}, Roles: []grounding.Section{}, Projects: []grounding.Section{}}

	type job struct {
		step string
		run  func(context.Context) error
	}
	var mu sync.Mutex
	jobs := []job{{"summary", func(ctx context.Context) error {
		summary, err := writeSummary(ctx, ask, in, plan, trace)
		mu.Lock()
		answer.Summary = summary
		mu.Unlock()
		return err
	}}}
	for i, entry := range in.Catalogue.Roles {
		limit := 3 + in.Catalogue.PageLimit - 1
		if i == 0 {
			limit = grounding.MaxFirstRoleBullets + in.Catalogue.PageLimit - 1
		}
		jobs = append(jobs, job{"role " + entry.ID, func(ctx context.Context) error {
			section, err := writeEntry(ctx, ask, in, plan, entry, limit, trace)
			mu.Lock()
			answer.Roles = append(answer.Roles, section)
			mu.Unlock()
			return err
		}})
	}
	for _, entry := range in.Catalogue.Projects {
		if !slices.Contains(plan.Projects, entry.ID) {
			continue
		}
		jobs = append(jobs, job{"project " + entry.ID, func(ctx context.Context) error {
			section, err := writeEntry(ctx, ask, in, plan, entry, grounding.MaxProjectBullets, trace)
			mu.Lock()
			answer.Projects = append(answer.Projects, section)
			mu.Unlock()
			return err
		}})
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	slots := make(chan struct{}, MaxParallel)
	var wg sync.WaitGroup
	var fatal error
	for _, j := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			if err := j.run(ctx); err != nil && !errors.Is(err, ErrNoAnswer) {
				mu.Lock()
				if fatal == nil {
					fatal = err
					cancel()
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if fatal != nil {
		return grounding.Answer{}, trace, fatal
	}
	answer.Roles = inOrder(answer.Roles, in.Catalogue.Roles)
	answer.Projects = inOrder(answer.Projects, in.Catalogue.Projects)
	checked := in.Catalogue.WithEquivalents(plan.Equivalents)
	answer = repair(ctx, ask, in, checked, plan, answer, trace)
	answer = review(ctx, ask, in, checked, plan, answer, trace)
	answer.Roles = inOrder(answer.Roles, in.Catalogue.Roles)
	answer.Projects = inOrder(answer.Projects, in.Catalogue.Projects)
	answer.Skills = Skills(in.Skills, in.Catalogue.Matched, written(answer))
	return answer, trace, nil
}

// run asks one step and keeps it in the trace.
func run(ctx context.Context, ask Ask, trace *Trace, name string, request claude.Request, read func(json.RawMessage) error) error {
	started := time.Now()
	var output json.RawMessage
	err := ask(ctx, name, request, func(raw json.RawMessage) error {
		if err := read(raw); err != nil {
			return err
		}
		output = raw
		return nil
	})
	step := Step{Name: name, Seconds: time.Since(started).Round(100 * time.Millisecond).Seconds(), Output: output}
	if err != nil {
		step.Error = err.Error()
	}
	trace.add(step)
	return err
}

func makePlan(ctx context.Context, ask Ask, in Input, trace *Trace) (grounding.Plan, error) {
	var answer struct {
		Plan grounding.Plan `json:"plan"`
	}
	request := claude.Request{System: system(planSystem), Schema: compact(planSchema),
		Prompt: in.Catalogue.Prompt(in.Job, in.Request, in.Catalogue.Known, in.Analysis)}
	err := run(ctx, ask, trace, "plan", request, func(raw json.RawMessage) error {
		if err := json.Unmarshal(raw, &answer); err != nil {
			return err
		}
		if answer.Plan.Angle == nil || strings.TrimSpace(answer.Plan.Angle.Say) == "" {
			return errors.New("the plan has no angle")
		}
		return nil
	})
	return answer.Plan, err
}

type analysisView struct {
	Role       string               `json:"role,omitempty"`
	Context    string               `json:"context,omitempty"`
	Priorities []grounding.Priority `json:"priorities"`
	Traits     []string             `json:"traits,omitempty"`
	Terms      []string             `json:"terms,omitempty"`
}

func view(analysis *grounding.Analysis) analysisView {
	if analysis == nil {
		return analysisView{Priorities: []grounding.Priority{}}
	}
	return analysisView{Role: analysis.Role, Context: analysis.Context, Priorities: analysis.Priorities, Traits: analysis.Traits, Terms: analysis.Terms}
}

func writeSummary(ctx context.Context, ask Ask, in Input, plan grounding.Plan, trace *Trace) ([]grounding.Sentence, error) {
	var answer struct {
		Summary []grounding.Sentence `json:"summary"`
	}
	role, avoid := "", []string{}
	if in.Analysis != nil {
		role = in.Analysis.Role
	}
	if plan.Angle != nil {
		avoid = plan.Angle.Avoid
	}
	prompt := message(in, map[string]any{
		"language":    cvdoc.LanguageOf(in.Request.Language),
		"role":        role,
		"positioning": plan.Positioning,
		"avoid":       avoid,
		"facts":       in.Catalogue.FactList(),
	})
	err := run(ctx, ask, trace, "summary", claude.Request{System: system(summarySystem), Schema: compact(summarySchema), Prompt: prompt},
		func(raw json.RawMessage) error {
			if err := json.Unmarshal(raw, &answer); err != nil {
				return err
			}
			if len(answer.Summary) == 0 {
				return errors.New("an empty summary")
			}
			return nil
		})
	return answer.Summary, err
}

func writeEntry(ctx context.Context, ask Ask, in Input, plan grounding.Plan, entry grounding.Entry, limit int, trace *Trace) (grounding.Section, error) {
	own := map[string]bool{}
	facts := []grounding.Fact{}
	for _, id := range entry.Facts {
		if fact, ok := in.Catalogue.Facts[id]; ok {
			own[id] = true
			facts = append(facts, fact)
		}
	}
	evidence := []grounding.Evidence{}
	for _, e := range plan.Evidence {
		cited := []string{}
		for _, id := range e.Facts {
			if own[id] {
				cited = append(cited, id)
			}
		}
		if len(cited) > 0 {
			evidence = append(evidence, grounding.Evidence{Theme: e.Theme, Facts: cited, Strength: e.Strength})
		}
	}
	prompt := message(in, map[string]any{
		"language": cvdoc.LanguageOf(in.Request.Language),
		"analysis": view(in.Analysis),
		"plan":     map[string]any{"angle": plan.Angle, "evidence": evidence},
		"entry":    entry,
		"facts":    facts,
		"limit":    limit,
		"skills":   in.Catalogue.Known,
		"job": map[string]any{"matched": nonNil(in.Catalogue.Matched), "related": in.Catalogue.Related,
			"missing": nonNil(in.Catalogue.Missing), "equivalents": plan.Equivalents},
	})
	var answer struct {
		Bullets []grounding.Sentence `json:"bullets"`
	}
	err := run(ctx, ask, trace, entry.ID, claude.Request{System: system(entrySystem), Schema: compact(entrySchema), Prompt: prompt},
		func(raw json.RawMessage) error {
			return json.Unmarshal(raw, &answer)
		})
	return grounding.Section{ID: entry.ID, Bullets: answer.Bullets}, err
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// inOrder is the sections in the order of their entries, without the ones that came back empty.
func inOrder(sections []grounding.Section, entries []grounding.Entry) []grounding.Section {
	ordered := []grounding.Section{}
	for _, entry := range entries {
		for _, section := range sections {
			if section.ID == entry.ID && len(section.Bullets) > 0 {
				ordered = append(ordered, section)
			}
		}
	}
	return ordered
}

// written is every sentence of the answer, to find the skills it names.
func written(answer grounding.Answer) string {
	var b strings.Builder
	add := func(sentences []grounding.Sentence) {
		for _, sentence := range sentences {
			b.WriteString(sentence.Text)
			b.WriteString("\n")
		}
	}
	add(answer.Summary)
	for _, section := range append(slices.Clone(answer.Roles), answer.Projects...) {
		add(section.Bullets)
	}
	return b.String()
}

// Skills is the CV's skills list, from the person's own list only: the ones the job asks for first, in the ad's
// order, then the ones the CV's sentences name, at most cvdoc.MaxSkills. A requirement the person does not list is
// never added, whatever a note or a tool shows.
func Skills(own, matched []string, text string) []string {
	skills := []string{}
	add := func(skill string) {
		if len(skills) < cvdoc.MaxSkills && !slices.ContainsFunc(skills, func(have string) bool { return cvdoc.SameSkill(have, skill) }) {
			skills = append(skills, skill)
		}
	}
	for _, requirement := range matched {
		for _, skill := range own {
			if cvdoc.SameSkill(skill, requirement) {
				add(skill)
			}
		}
	}
	for _, skill := range own {
		if cvdoc.NamesSkill(text, skill) {
			add(skill)
		}
	}
	return skills
}
