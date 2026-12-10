package unit_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"cv/internal/claude"
	"cv/internal/cvdoc"
	"cv/internal/grounding"
	"cv/internal/models"
	"cv/internal/pipeline"
	"cv/internal/writer"
)

func bankCatalogue(t *testing.T) grounding.Catalogue {
	t.Helper()
	return grounding.Build(richProfile(t), cvdoc.Job{}, request(), now)
}

func recordedStories(t *testing.T) grounding.StoriesAnswer {
	t.Helper()
	answer, err := grounding.ParseStories(storiesOutput)
	if err != nil {
		t.Fatal(err)
	}
	return answer
}

func TestTheBankKeepsStoriesFromOneEntryWithAReflection(t *testing.T) {
	stories, refusals := bankCatalogue(t).AssembleStories(recordedStories(t), grounding.MaxBankStories)
	equal(t, refusals, []string{})
	equal(t, len(stories), 3)
	equal(t, stories[0], models.Story{Title: "Deployment pipelines for internal services", From: "DevOps Engineer at Verde Cloud", About: "experience:r1",
		Situation: "At Verde Cloud I work on internal services.", Task: "The internal services needed a way to reach production.",
		Action: "I built and maintained the deployment pipelines for them.", Result: "The internal services are deployed through the pipelines I maintain.",
		Reflection: "I keep the pipelines as the one way the internal services reach production.", Topics: []string{"delivery", "ownership"},
		Facts: []string{"E1", "E1.B1"}, Sources: map[string]string{"E1": "DevOps Engineer at Verde Cloud, Iași, 03/2022 – Present",
			"E1.B1": "Built and maintained deployment pipelines for internal services."}, Status: "ok", Owner: "E1"})
	equal(t, stories[2].About, "projects:p1")

	var schema map[string]any
	if err := json.Unmarshal([]byte(grounding.StoriesSchema()), &schema); err != nil {
		t.Fatal(err)
	}
	if _, err := grounding.ParseStories(json.RawMessage(`[]`)); err == nil {
		t.Fatal("a bank is an object")
	}
	if !strings.Contains(grounding.StoriesSystem, "`refused`") || !strings.Contains(grounding.StoriesSystem, "`reflection`") {
		t.Fatal("the bank prompt lacks the refused claims or the reflection")
	}
	edited := stories[1]
	edited.Topics = nil
	prompt := bankCatalogue(t).WithRefused([]string{"I led a team of 20."}).StoriesPrompt([]models.Story{edited})
	for _, want := range []string{`"language":"en"`, `"write":9`, `"kept":[{"title":"Nightly backups","entry":"E2","topics":[]}]`, `"id":"E2.B2"`,
		`"refused":["I led a team of 20."]`} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt lacks %s: %s", want, prompt)
		}
	}
	if strings.Contains(prompt, `"J1"`) {
		t.Fatal("the bank is written without a job")
	}
	equal(t, grounding.StoriesToWrite(12), 0)
}

func TestABankStoryFailingACheckIsDroppedWhole(t *testing.T) {
	answer := recordedStories(t)
	third := answer.Stories[2]
	answer.Stories[0].Entry = ""
	answer.Stories[1].Reflection = []grounding.Sentence{{Text: "I learned to restore 30 servers.", Facts: []string{"E2.B2"}}}
	answer.Stories[2].Topics = []string{"learning", "trivia", "learning", " delivery "}
	answer.Stories = append(answer.Stories, grounding.StoryAnswer{ID: "s4", Entry: "E7"}, third)
	stories, refusals := bankCatalogue(t).AssembleStories(answer, grounding.MaxBankStories)
	equal(t, refusals, []string{"story s1: comes from no known role or project ", "story s2 reflection sentence 1: names 30, which no cited fact holds",
		"story s2: reflection is empty after the checks", "story s4: comes from no known role or project E7", "story s3: its title is used twice"})
	equal(t, len(stories), 1)
	equal(t, stories[0].Topics, []string{"learning", "delivery"})

	answer = recordedStories(t)
	answer.Stories[0].Action = append(answer.Stories[0].Action, grounding.Sentence{Text: "I also restored backups.", Facts: []string{"E2.B2"}})
	answer.Stories[1].Title = strings.Repeat("t", grounding.MaxStoryTitle+1)
	answer.Stories[2].Title = "Uptime of 99.95%"
	stories, refusals = bankCatalogue(t).AssembleStories(answer, grounding.MaxBankStories)
	equal(t, refusals, []string{"story s1 action sentence 2: cites E2.B2, which is not about E1", "story s2: title over 120 characters",
		"story s3 title: names 99.95, which no cited fact holds"})
	equal(t, len(stories), 1)
	equal(t, stories[0].Action, "I built and maintained the deployment pipelines for them.")

	long := strings.Repeat("I run the containers in my home lab every day. ", 22)
	answer = recordedStories(t)
	answer.Stories[2].Result = []grounding.Sentence{{Text: long, Facts: []string{"P1.B1"}}}
	stories, refusals = bankCatalogue(t).WithRefused([]string{"I set up the backups and checked that they ran every night."}).
		AssembleStories(answer, grounding.MaxBankStories)
	equal(t, refusals, []string{"story s2 action sentence 1: is a claim the person refused", "story s2: action is empty after the checks",
		"story s3 result sentence 1: too long", "story s3: result is empty after the checks"})
	equal(t, len(stories), 1)
	stories, refusals = bankCatalogue(t).AssembleStories(recordedStories(t), 1)
	equal(t, refusals, []string{"story s2: over 1 stories", "story s3: over 1 stories"})
	equal(t, len(stories), 1)

	answer = recordedStories(t)
	answer.Stories[2].Result = []grounding.Sentence{{Text: "It runs containers.", Facts: []string{"P1.B1"}}, {Text: strings.Repeat("a", 290), Facts: []string{"P1.B1"}},
		{Text: strings.Repeat("b", 290), Facts: []string{"P1.B1"}}, {Text: strings.Repeat("c", 290), Facts: []string{"P1.B1"}}, {Text: strings.Repeat("d", 290), Facts: []string{"P1.B1"}}}
	_, refusals = bankCatalogue(t).AssembleStories(answer, grounding.MaxBankStories)
	equal(t, refusals, []string{"story s3: result over 1000 characters"})

	c := interviewCatalogue(t, "en")
	equal(t, c.CheckStory(grounding.Sentence{Text: "I speak at local meetups.", Facts: []string{"A1", "S1"}}, ""), "")
	equal(t, c.CheckStory(grounding.Sentence{Text: "I speak at local meetups about my lab.", Facts: []string{"P1", "A1"}}, "P1"), "cites A1, which is not about P1")
	equal(t, c.CheckStory(grounding.Sentence{Text: "I keep notes.", Facts: []string{"E1.B1"}}, ""), "cites E1.B1, which is not about the person as a whole")
	equal(t, c.CheckStory(grounding.Sentence{Text: "The ad wants it.", Facts: []string{"J1"}}, "E1"), "cites J1, which is not about E1")
	equal(t, c.CheckStory(grounding.Sentence{Text: "I built pipelines like Capgemini Romania does.", Facts: []string{"E1.B1"}}, "E1"),
		"names Capgemini Romania, the company being applied to")
}

func TestAStoryHoldsOnlyWhileItsFactsDo(t *testing.T) {
	bank := sampleBank(t)
	c := interviewCatalogue(t, "en")
	held, ok := c.HoldStory(bank[1])
	equal(t, ok, true)
	equal(t, held.Owner, "E2")
	equal(t, held.Facts, []string{"E2", "E2.B1", "E2.B2"})

	profile := richProfile(t)
	profile.Experience = append([]models.Experience{{ID: "r0", Role: "Platform Engineer", Company: "Nova", Start: "2025-01"}}, profile.Experience...)
	moved := grounding.Build(profile, engineJob(t, 0), request(), now)
	held, ok = moved.HoldStory(bank[0])
	equal(t, ok, true)
	equal(t, held.Owner, "E2")
	equal(t, held.Facts, []string{"E2", "E2.B1"})
	equal(t, held.Sources["E2.B1"], "Built and maintained deployment pipelines for internal services.")

	profile = richProfile(t)
	profile.Experience[1].Bullets[1].Text = "Set up backups every week"
	if _, ok := grounding.Build(profile, engineJob(t, 0), request(), now).HoldStory(bank[1]); ok {
		t.Fatal("a story whose fact changed does not hold")
	}
	profile = richProfile(t)
	profile.Projects = nil
	gone := grounding.Build(profile, engineJob(t, 0), request(), now)
	if _, ok := gone.HoldStory(bank[2]); ok {
		t.Fatal("a story whose project is gone does not hold")
	}
	if _, ok := c.WithRefused([]string{"They keep an uptime of 99.9%"}).HoldStory(bank[2]); ok {
		t.Fatal("a story holding a refused claim does not hold")
	}

	at := time.Now()
	edited := bank[2]
	edited.EditedAt, edited.Result = &at, "They keep an uptime of 99.9%."
	held, ok = gone.HoldStory(edited)
	equal(t, ok, true)
	equal(t, held.Facts, []string{})
	equal(t, held.Owner, "")
	held, ok = c.WithRefused([]string{"They keep an uptime of 99.9%"}).HoldStory(edited)
	equal(t, ok, true)
	equal(t, held.Facts, []string{"P1", "P1.B1"})
}

func TestWriterWritesTheBankAndSaysWhyNot(t *testing.T) {
	model := &fakeModel{replies: []modelReply{{output: storiesOutput}}}
	at := time.Now()
	kept := models.Story{Title: "My own story", About: "experience:r2", EditedAt: &at}
	bank := writer.New(model).Stories(context.Background(), models.StorySource{Profile: richProfile(t), Language: "en", Kept: []models.Story{kept},
		Refused: []string{"I keep a home lab."}})
	equal(t, bank.Status, models.InterviewReady)
	equal(t, bank.Model, "claude-sonnet-5-5")
	equal(t, len(bank.Stories), 2)
	equal(t, bank.Refused, 2)
	equal(t, model.last.Task, "stories")
	for _, want := range []string{`"write":9`, `"kept":[{"title":"My own story","entry":"E2"`, `"refused":["I keep a home lab."]`} {
		if !strings.Contains(model.last.Prompt, want) {
			t.Fatalf("prompt lacks %s: %s", want, model.last.Prompt)
		}
	}

	full := make([]models.Story, grounding.MaxBankStories)
	idle := &fakeModel{replies: []modelReply{{output: storiesOutput}}}
	if bank := writer.New(idle).Stories(context.Background(), models.StorySource{Profile: richProfile(t), Kept: full}); bank.Status != models.InterviewReady ||
		len(bank.Stories) != 0 || idle.calls != 0 {
		t.Fatalf("a full bank asks nothing: %+v", bank)
	}
	equal(t, writer.New(nil).Stories(context.Background(), models.StorySource{Language: "ro"}),
		models.StoryBank{Language: "ro", Status: models.InterviewFailed, Reason: models.RulesOff})
	for _, tc := range []struct {
		replies []modelReply
		reason  string
	}{
		{[]modelReply{{err: claude.ErrNoToken}}, models.NoToken},
		{[]modelReply{{err: claude.ErrFailed}}, models.ClaudeFailed},
		{[]modelReply{{output: json.RawMessage(`[]`)}, {output: json.RawMessage(`{"stories":[{"id":"s1","entry":"E9"}]}`)}}, models.ClaudeFailed},
	} {
		bank := writer.New(&fakeModel{replies: tc.replies}).Stories(context.Background(), models.StorySource{Profile: richProfile(t), Language: "en"})
		equal(t, bank.Status, models.InterviewFailed)
		equal(t, bank.Reason, tc.reason)
	}
	limited := &fakeModel{replies: []modelReply{{err: &claude.LimitError{Until: time.Now().Add(time.Hour)}}}}
	w := writer.New(limited)
	equal(t, w.Stories(context.Background(), models.StorySource{Profile: richProfile(t)}).Reason, models.UsageLimit)
	if bank := w.Stories(context.Background(), models.StorySource{Profile: richProfile(t)}); bank.Reason != models.UsageLimit || bank.LimitUntil == nil {
		t.Fatalf("a known limit: %+v", bank)
	}
	equal(t, limited.calls, 1)
}

func TestARefusedClaimIsNeverWrittenInTheCVOrTheLetter(t *testing.T) {
	c, job := catalogue(t)
	rules := cvdoc.Write(richProfile(t), job, request(), now).Tailored
	refused := c.WithRefused([]string{"developed and maintained CI/CD pipelines for internal services with Git", "Wrote SQL queries and reports for the data team."})
	document, refusals := refused.Assemble(syntheticAnswer(t), job, rules)
	equal(t, refusals, []string{"summary: claims Snowflake, which the profile does not show", "E1: is a claim the person refused",
		"E1: names 40, which no cited fact holds"})
	for _, bullet := range document.Experience[0].Bullets {
		if bullet == "Developed and maintained CI/CD pipelines for internal services with Git." || bullet == "Wrote SQL queries and reports for the data team." {
			t.Fatalf("a refused claim came back: %v", document.Experience[0].Bullets)
		}
	}
	if !strings.Contains(refused.Prompt(job, request(), refused.Known, nil), `"refused":["developed and maintained CI/CD pipelines`) ||
		strings.Contains(c.Prompt(job, request(), c.Known, nil), `"refused"`) {
		t.Fatal("the CV prompt names the refused claims only when there are some")
	}

	letter := letterCatalogue(t).WithRefused([]string{"I run 12 containers in my home lab with an uptime of 99.9%"})
	answer, err := grounding.ParseLetter(letterOutput)
	if err != nil {
		t.Fatal(err)
	}
	texts, refusals := letter.AssembleLetter(answer, grounding.Addressing{Person: "Andrei Popescu", Company: "Capgemini Romania", Title: "Snowflake Administrator DevOps"})
	equal(t, strings.Contains(texts.CoverLetter, "12 containers in my home lab"), false)
	equal(t, strings.Contains(strings.Join(refusals, "\n"), "is a claim the person refused"), true)
	if !strings.Contains(letter.LetterPrompt(nil, engineJob(t, 0), sampleDocument(t), nil), `"refused":["I run 12 containers`) {
		t.Fatal("the letter prompt names the refused claims")
	}
	for _, system := range []string{grounding.System, grounding.LetterSystem, grounding.InterviewSystem} {
		if !strings.Contains(system, "`refused`") {
			t.Fatal("a prompt that writes sentences is told about the refused claims")
		}
	}

	model := &fakeModel{replies: []modelReply{{output: analysisOutput}, {output: letterOutput}}}
	queued := letterTask(t)
	queued.Refused = []string{"I run 12 containers in my home lab with an uptime of 99.9%"}
	written := writer.New(model).Letter(context.Background(), queued, readyCv(t), "")
	equal(t, written.Status, models.LetterReady)
	equal(t, strings.Contains(written.Texts.CoverLetter, "12 containers in my home lab"), false)
	equal(t, strings.Contains(model.last.Prompt, `"refused":["I run 12 containers`), true)
}

func TestTheCVWriterAndThePipelineGetTheRefusedClaims(t *testing.T) {
	model := &fakeModel{replies: []modelReply{{output: analysisOutput}, {output: syntheticOutput(t)}}}
	queued := task(t)
	queued.Refused = []string{"Developed and maintained CI/CD pipelines for internal services with Git."}
	written, by, err := writer.New(model).Write(context.Background(), queued)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, by.WrittenBy, models.WrittenByClaude)
	for _, bullet := range written.Tailored.Experience[0].Bullets {
		equal(t, bullet == queued.Refused[0], false)
	}
	equal(t, strings.Contains(model.last.Prompt, `"refused":["Developed and maintained`), true)

	c, job := catalogue(t)
	steps := newStepModel()
	in := pipeline.Input{Catalogue: c.WithRefused([]string{"Kept the office servers patched."}), Job: job, Request: request(), Skills: []string{"Python"}}
	answer, _, err := pipeline.Write(context.Background(), steps.ask, in)
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []string{"summary", "E1", "review"} {
		if !strings.Contains(steps.asked[step].Prompt, `"refused":["Kept the office servers patched."]`) {
			t.Fatalf("step %s lacks the refused claims: %s", step, steps.asked[step].Prompt)
		}
	}
	if !strings.Contains(steps.asked["E1"].System, "`refused`") {
		t.Fatal("the pipeline's shared rules name the refused claims")
	}
	equal(t, len(answer.Roles) > 0, true)
}
