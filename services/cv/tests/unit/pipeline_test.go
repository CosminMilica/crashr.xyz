package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cv/internal/claude"
	"cv/internal/pipeline"
	"cv/internal/writer"
)

const planAnswer = `{"plan":{"positioning":"A DevOps engineer for a data team.","evidence":[{"theme":"CI/CD","facts":["E1.B1","E2.B1"],"strength":"direct"}],
"responsibilities":[],"equivalents":[],"angle":{"lead":"CI/CD","say":"DevOps engineer who keeps releases moving.","avoid":["owning data pipelines"]},"projects":["P1"]}}`

// stepModel answers each step of the pipeline from replies, by step name, and records what it was asked.
type stepModel struct {
	mu      sync.Mutex
	replies map[string]string
	errs    map[string]error
	asked   map[string]claude.Request
	running atomic.Int32
	most    atomic.Int32
}

func (s *stepModel) ask(ctx context.Context, step string, request claude.Request, read func(json.RawMessage) error) error {
	now := s.running.Add(1)
	defer s.running.Add(-1)
	for {
		most := s.most.Load()
		if now <= most || s.most.CompareAndSwap(most, now) {
			break
		}
	}
	time.Sleep(5 * time.Millisecond)
	s.mu.Lock()
	s.asked[step] = request
	reply, err := s.replies[step], s.errs[step]
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if read(json.RawMessage(reply)) != nil {
		return pipeline.ErrNoAnswer
	}
	return nil
}

func newStepModel() *stepModel {
	return &stepModel{asked: map[string]claude.Request{}, errs: map[string]error{}, replies: map[string]string{
		"plan":    planAnswer,
		"summary": `{"summary":[{"text":"DevOps engineer who keeps releases moving for a small team.","facts":["E1"]}]}`,
		"E1":      `{"bullets":[{"text":"Built the CI pipelines every service ships through.","facts":["E1.B1"],"serves":"CI/CD"}]}`,
		"E2":      `{"bullets":[{"text":"Kept the office servers patched.","facts":["E2.B1"],"serves":"CI/CD"}]}`,
		"P1":      `{"bullets":[{"text":"Runs 12 containers at home with 99.9% uptime.","facts":["P1.B1"],"serves":"CI/CD"}]}`,
	}}
}

func TestPipelineWritesFromThePlanInSmallSteps(t *testing.T) {
	c, job := catalogue(t)
	model := newStepModel()
	in := pipeline.Input{Catalogue: c, Job: job, Request: request(), Skills: []string{"Python", "SQL", "Git", "Docker", "CI/CD", "Bash", "Jenkins"}}
	answer, trace, err := pipeline.Write(context.Background(), model.ask, in)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, answer.Plan.Angle.Say, "DevOps engineer who keeps releases moving.")
	equal(t, answer.Summary[0].Text, "DevOps engineer who keeps releases moving for a small team.")
	equal(t, []string{answer.Roles[0].ID, answer.Roles[1].ID}, []string{"E1", "E2"})
	equal(t, answer.Projects[0].ID, "P1")
	equal(t, answer.Skills, []string{"SQL", "Git", "CI/CD", "Python"})

	names := []string{}
	for _, step := range trace.Steps {
		names = append(names, step.Name)
	}
	equal(t, names[0], "plan")
	equal(t, names[len(names)-1], "review")
	equal(t, len(names), 6)
	equal(t, strings.Contains(string(trace.JSON()), `"pipeline":"v2"`), true)

	equal(t, strings.Contains(model.asked["plan"].System, "Code checks every sentence"), true)
	equal(t, strings.Contains(model.asked["summary"].Prompt, `"positioning":`), true)
	equal(t, strings.Contains(model.asked["summary"].Prompt, `"say"`), false)
	equal(t, strings.Contains(model.asked["summary"].Prompt, `"priorities"`), false)
	equal(t, strings.Contains(model.asked["summary"].System, "The three parts, in this order"), true)
	equal(t, strings.Contains(model.asked["E2"].Prompt, `"E1.B1"`), false)
	equal(t, strings.Contains(model.asked["E2"].Prompt, `"limit":3`), true)
	equal(t, strings.Contains(model.asked["E1"].Prompt, `"limit":5`), true)
	equal(t, model.most.Load() <= pipeline.MaxParallel, true)
}

func TestPipelineLeavesOutAStepWithNoAnswerAndStopsWhenClaudeCannotWrite(t *testing.T) {
	c, job := catalogue(t)
	in := pipeline.Input{Catalogue: c, Job: job, Request: request(), Skills: []string{"Python"}}

	model := newStepModel()
	model.replies["E2"] = `not json`
	model.replies["plan"] = strings.Replace(planAnswer, `"projects":["P1"]`, `"projects":[]`, 1)
	answer, trace, err := pipeline.Write(context.Background(), model.ask, in)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, len(answer.Roles), 1)
	equal(t, len(answer.Projects), 0)
	failed := ""
	for _, step := range trace.Steps {
		if step.Name == "E2" {
			failed = step.Error
		}
	}
	equal(t, failed, pipeline.ErrNoAnswer.Error())

	limited := errors.New("usage limit")
	model = newStepModel()
	model.errs["E1"] = limited
	if _, _, err := pipeline.Write(context.Background(), model.ask, in); !errors.Is(err, limited) {
		t.Fatalf("a stop ends the CV: %v", err)
	}

	model = newStepModel()
	model.replies["plan"] = `{"plan":{"positioning":"x","evidence":[],"responsibilities":[],"equivalents":[],"angle":{"lead":"","say":" ","avoid":[]},"projects":[]}}`
	if _, trace, err := pipeline.Write(context.Background(), model.ask, in); !errors.Is(err, pipeline.ErrNoAnswer) || trace.Steps[0].Name != "plan" {
		t.Fatalf("a plan with no angle is no plan: %v", err)
	}
}

func TestPipelineSkillsComeOnlyFromThePersonsOwnList(t *testing.T) {
	own := []string{"Python", "GitHub Actions", "FluxCD", "Kubernetes", "Terraform"}
	equal(t, pipeline.Skills(own, []string{"Kubernetes", "Jenkins", "Flux CD", "Ansible"}, "Wrote Terraform modules."),
		[]string{"Kubernetes", "FluxCD", "Terraform"})
	equal(t, pipeline.Skills(nil, []string{"Kubernetes"}, "Ran Kubernetes."), []string{})
}

// routedModel answers the writer's v2 steps by what each asks: the analysis, the plan, the summary, then each entry
// by its id. It is safe for the parallel steps.
type routedModel struct {
	mu      sync.Mutex
	replies map[string]json.RawMessage
	err     error
	steps   []string
}

func (r *routedModel) Run(_ context.Context, req claude.Request) (json.RawMessage, error) {
	step := "analysis"
	switch {
	case strings.Contains(req.System, "You plan how"):
		step = "plan"
	case strings.Contains(req.System, "You write the summary"):
		step = "summary"
	case strings.Contains(req.System, "You write the bullets"):
		step = req.Prompt[strings.Index(req.Prompt, `"entry":{"id":"`)+len(`"entry":{"id":"`):]
		step = step[:strings.Index(step, `"`)]
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.steps = append(r.steps, step)
	if r.err != nil && step != "analysis" {
		return nil, r.err
	}
	return r.replies[step], nil
}

func (r *routedModel) Model() string  { return "claude-sonnet-5-5" }
func (r *routedModel) HasToken() bool { return true }

func TestWriterWritesWithThePipelineAndKeepsItsTrace(t *testing.T) {
	model := &routedModel{replies: map[string]json.RawMessage{"analysis": analysisOutput}}
	for step, reply := range newStepModel().replies {
		model.replies[step] = json.RawMessage(reply)
	}
	written, by := writeWith(t, writer.New(model).UsePipeline(pipeline.Name))
	equal(t, by.WrittenBy, "claude")
	equal(t, by.Refused, 0)
	equal(t, written.Tailored.Summary, "DevOps engineer who keeps releases moving for a small team.")
	equal(t, written.Tailored.Experience[0].Bullets, []string{"Built the CI pipelines every service ships through."})
	equal(t, written.Tailored.Skills, []string{"Python"})
	var trace pipeline.Trace
	if err := json.Unmarshal(by.Trace, &trace); err != nil {
		t.Fatal(err)
	}
	equal(t, trace.Pipeline, "v2")
	equal(t, trace.Steps[0].Name, "plan")
	equal(t, model.steps[0], "analysis")

	limited := &routedModel{replies: model.replies, err: &claude.LimitError{Until: time.Now().Add(time.Hour)}}
	_, by = writeWith(t, writer.New(limited).UsePipeline(pipeline.Name))
	equal(t, by.WrittenBy, "rules")
	equal(t, by.RulesReason, "usage_limit")
	equal(t, len(by.Trace) > 0, true)

	failing := &routedModel{replies: map[string]json.RawMessage{"analysis": analysisOutput, "plan": json.RawMessage(`{}`)}}
	_, by = writeWith(t, writer.New(failing).UsePipeline(pipeline.Name))
	equal(t, by.RulesReason, "claude_failed")
}

func TestPipelineRepairsWhatCodeRefusesOrFlagsAndDropsWhatStaysRefused(t *testing.T) {
	c, job := catalogue(t)
	in := pipeline.Input{Catalogue: c, Job: job, Request: request(), Skills: []string{"Python"}}
	model := newStepModel()
	model.replies["summary"] = `{"summary":[{"text":"I cut release time by 80% for a small team.","facts":["E1"]}]}`
	model.replies["E1"] = `{"bullets":[{"text":"Built 40 pipelines for every service.","facts":["E1.B1"],"serves":"CI/CD"},` +
		`{"text":"Kept the build green.","facts":["E1.B2"],"serves":"CI/CD"}]}`
	model.replies["repair 1"] = `{"fixes":[{"where":"summary","index":0,"text":"DevOps engineer who keeps releases moving for a small team.","facts":["E1"]},` +
		`{"where":"E1","index":0,"text":"Built the pipelines every service ships through.","facts":["E1.B1"]}]}`
	model.replies["review"] = `{"order":[{"id":"E1","bullets":[1,0]}],"rewrites":[` +
		`{"where":"E1","index":1,"text":"Kept 99 builds green.","facts":["E1.B2"]},` +
		`{"where":"E2","index":0,"text":"Patched the office servers every week.","facts":["E2.B1"]}],"changes":["Led with the build."]}`
	answer, trace, err := pipeline.Write(context.Background(), model.ask, in)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, answer.Summary[0].Text, "DevOps engineer who keeps releases moving for a small team.")
	equal(t, answer.Roles[0].Bullets[0].Text, "Kept the build green.")
	equal(t, answer.Roles[0].Bullets[1].Text, "Built the pipelines every service ships through.")
	equal(t, answer.Roles[1].Bullets[0].Text, "Patched the office servers every week.")
	equal(t, answer.Changes, []string{"Led with the build."})
	repaired := model.asked["repair 1"].Prompt
	equal(t, strings.Contains(repaired, "first-person: I"), true)
	equal(t, strings.Contains(repaired, "the summary, figures: 80%"), true)
	equal(t, strings.Contains(repaired, "names 40, which no cited fact holds"), true)
	equal(t, strings.Contains(repaired, `"where":"E2"`), false)
	names := []string{}
	for _, step := range trace.Steps {
		names = append(names, step.Name)
	}
	equal(t, slices.Contains(names, "repair 2"), false)

	stubborn := newStepModel()
	stubborn.replies["E1"] = `{"bullets":[{"text":"Built 40 pipelines.","facts":["E1.B1"],"serves":"CI/CD"},{"text":"Kept the build green.","facts":["E1.B2"],"serves":"CI/CD"}]}`
	stubborn.replies["repair 1"] = `{"fixes":[{"where":"E1","index":0,"text":"Built 41 pipelines.","facts":["E1.B1"]}]}`
	stubborn.replies["repair 2"] = stubborn.replies["repair 1"]
	answer, _, err = pipeline.Write(context.Background(), stubborn.ask, in)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, len(answer.Roles[0].Bullets), 1)
	equal(t, answer.Roles[0].Bullets[0].Text, "Kept the build green.")
}

func TestPipelineRepairsABulletThatDropsItsResultAndKeepsNumbersThroughTheReview(t *testing.T) {
	c, job := catalogue(t)
	in := pipeline.Input{Catalogue: c, Job: job, Request: request(), Skills: []string{"Python"}}
	model := newStepModel()
	model.replies["P1"] = `{"bullets":[{"text":"Runs a small cluster at home.","facts":["P1.B1"],"serves":"CI/CD"}]}`
	model.replies["repair 1"] = `{"fixes":[{"where":"P1","index":0,"text":"Runs 12 containers at home with 99.9% uptime.","facts":["P1.B1"]}]}`
	model.replies["review"] = `{"order":[],"rewrites":[{"where":"P1","index":0,"text":"Runs a home lab for learning.","facts":["P1.B1"]}],"changes":[]}`
	answer, _, err := pipeline.Write(context.Background(), model.ask, in)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, strings.Contains(model.asked["repair 1"].Prompt, "no-result: P1.B1"), true)
	equal(t, answer.Projects[0].Bullets[0].Text, "Runs 12 containers at home with 99.9% uptime.")
}
