package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"cv/internal/apperrors"
	"cv/internal/claude"
	"cv/internal/cvdoc"
	"cv/internal/grounding"
	"cv/internal/identity"
	"cv/internal/models"
	"cv/internal/render"
	"cv/internal/routes"
	"cv/internal/services"
	"cv/internal/writer"
	"cv/tests/testutil"
)

// interviewOutput is tests/testdata/agents/interview.json, a recorded prep for the sample profile and the first seed job: every sentence rests on the facts
// it cites.
var interviewOutput = func() json.RawMessage {
	raw, err := os.ReadFile("../testdata/agents/interview.json")
	if err != nil {
		panic(err)
	}
	return raw
}()

func interviewCatalogue(t *testing.T, language string) grounding.Catalogue {
	t.Helper()
	c, job := catalogue(t, func(r *models.CvRequest) { r.Language = language })
	return c.WithJob(job)
}

func recordedInterview(t *testing.T) grounding.InterviewAnswer {
	t.Helper()
	answer, err := grounding.ParseInterview(interviewOutput)
	if err != nil {
		t.Fatal(err)
	}
	return answer
}

func assembleWith(t *testing.T, change func(*grounding.InterviewAnswer)) (models.InterviewContent, []string) {
	t.Helper()
	answer := recordedInterview(t)
	change(&answer)
	return interviewCatalogue(t, "en").AssembleInterview(answer)
}

func storyIDs(content models.InterviewContent) []string {
	ids := []string{}
	for _, story := range content.Stories {
		ids = append(ids, story.Title)
	}
	return ids
}

func TestACleanPrepKeepsEverythingAndListsTheQuestionsWithoutAStory(t *testing.T) {
	content, refusals := assembleWith(t, func(*grounding.InterviewAnswer) {})
	equal(t, refusals, []string{})
	equal(t, len(content.Questions), 6)
	s1, s2, s3 := "s1", "s2", "s3"
	equal(t, content.Questions[0], models.InterviewQuestion{ID: "q1", Kind: "role", Text: "Tell us about the delivery work you do today.",
		Why: "The role automates deployment through CI/CD pipelines, which is your current work.", Story: &s1, Facts: []string{"J6", "E1.B1"}})
	equal(t, content.Questions[2].Story, &s2)
	equal(t, content.Questions[3].Story, (*string)(nil))
	equal(t, content.Questions[5].Story, &s3)
	equal(t, content.Stories[0], models.InterviewStory{ID: "s1", Title: "Deployment pipelines for internal services", From: "DevOps Engineer at Verde Cloud",
		About: "experience:r1", Situation: "At Verde Cloud I work on internal services.",
		Task: "The internal services needed a way to reach production.", Action: "I built and maintained the deployment pipelines for them.",
		Result: "The internal services are deployed through the pipelines I maintain.", Facts: []string{"E1", "E1.B1"}})
	equal(t, content.Stories[2].About, "projects:p1")
	equal(t, content.Stories[2].From, "Home lab")
	equal(t, content.Ask, []string{"Which Knowledge Domains would the team onboard first?",
		"How is the work on Terraform modules split across the team?", "How do you track cost consumption on the platform today?"})
	equal(t, content.Missing, []models.InterviewMissing{
		{Question: "What is your experience with Terraform?", About: "experience:r1", Hint: "Whether you have written infrastructure as code in any tool, and where."},
		{Question: "How do you monitor services?", About: "experience:r1", Hint: "What you watched and how you were alerted."},
		{Question: "How have you worked with Snowflake?", About: "", Hint: "Any work with a data warehouse."}})
	equal(t, content.Sources["J8"], "Develop and maintain Terraform modules and reusable deployment templates.")
	equal(t, content.Sources["P1.B1"], "Runs 12 containers, uptime of 99.9%.")
	equal(t, len(content.Sources), 11)

	var schema map[string]any
	if err := json.Unmarshal([]byte(grounding.InterviewSchema()), &schema); err != nil {
		t.Fatal(err)
	}
	if _, err := grounding.ParseInterview(json.RawMessage(`[]`)); err == nil {
		t.Fatal("a prep is an object")
	}
	if strings.Contains(grounding.InterviewSystem, "{{") || !strings.Contains(grounding.InterviewSystem, "STAR") {
		t.Fatal("the prompt keeps a placeholder")
	}
	for _, cliche := range cvdoc.LetterCliches {
		if !strings.Contains(grounding.InterviewSystem, `"`+cliche+`"`) {
			t.Fatalf("interview prompt does not forbid %q", cliche)
		}
	}
	prompt := interviewCatalogue(t, "ro").InterviewPrompt(nil, engineJob(t, 0), nil)
	for _, want := range []string{`"language":"ro"`, `"cv":null`, `"missing":["Snowflake","Terraform","Infrastructure as Code","RBAC"]`, `"id":"J8"`, `"related":[]`} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt lacks %s: %s", want, prompt)
		}
	}
}

func TestAnInventedNumberLosesItsSentenceOrItsQuestion(t *testing.T) {
	content, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Stories[0].Action = append(a.Stories[0].Action, grounding.Sentence{Text: "I cut the deploy time by 50%.", Facts: []string{"E1.B1"}})
		a.Questions[1].Why.Text = "The ad asks to automate deployment for 40 teams."
		a.Questions[4].Text = "How do you monitor 30 services?"
	})
	equal(t, len(refusals), 3)
	equal(t, strings.Contains(refusals[0], "names 50, which no cited fact holds"), true)
	equal(t, strings.Contains(refusals[1], "question q2: why: names 40"), true)
	equal(t, strings.Contains(refusals[2], "question q5: names 30"), true)
	equal(t, content.Stories[0].Action, "I built and maintained the deployment pipelines for them.")
	equal(t, len(content.Questions), 4)
	equal(t, content.Questions[1].ID, "q2")
	equal(t, content.Questions[1].Text, "Tell us about a time you made sure a routine task really ran.")
}

func TestAnUnknownFactOrAFactOfAnotherRoleDropsTheWholeStory(t *testing.T) {
	content, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Stories[0].Situation = append(a.Stories[0].Situation, grounding.Sentence{Text: "I also wrote the runbooks.", Facts: []string{"E1.B9"}})
		a.Stories[1].Task = []grounding.Sentence{{Text: "I responded to incidents on call.", Facts: []string{"E1.B3"}}}
		a.Stories = append(a.Stories, grounding.InterviewStory{ID: "s9", Entry: "E7"})
	})
	equal(t, refusals, []string{"story s1 situation sentence 2: cites an unknown fact E1.B9",
		"story s2 task sentence 1: cites E1.B3, which is not about E2", "story s2: task is empty after the checks", "story s9: comes from an unknown entry E7"})
	equal(t, storyIDs(content), []string{"Deployment pipelines for internal services", "A home lab"})
	equal(t, content.Stories[1].ID, "s2")
	s2 := "s2"
	equal(t, content.Questions[5].Story, &s2)
	equal(t, content.Questions[2].Story, (*string)(nil))
	equal(t, content.Missing[0], models.InterviewMissing{Question: "Tell us about a time you made sure a routine task really ran.",
		About: "experience:r2", Hint: "What you checked and how often."})
	if _, ok := content.Sources["E2.B2"]; ok {
		t.Fatal("a dropped story's facts are no source")
	}

	c := interviewCatalogue(t, "en")
	equal(t, c.CheckStory(grounding.Sentence{Text: "I speak at local meetups.", Facts: []string{"A1", "S1"}}, ""), "")
	equal(t, c.CheckStory(grounding.Sentence{Text: "I speak at local meetups about my lab.", Facts: []string{"P1", "A1"}}, "P1"), "cites A1, which is not about P1")
	equal(t, c.CheckStory(grounding.Sentence{Text: "I keep notes.", Facts: []string{"E1.B1"}}, ""), "cites E1.B1, which is not about the person as a whole")
	equal(t, c.CheckStory(grounding.Sentence{Text: "I keep notes.", Facts: []string{"J1"}}, ""), "cites J1, which is not about the person as a whole")
	equal(t, c.CheckStory(grounding.Sentence{Text: "The ad wants it.", Facts: []string{"J1"}}, "E1"), "cites J1, which is not about E1")
	equal(t, c.CheckStory(grounding.Sentence{Text: "Nothing cited."}, "E1"), "cites no fact")
	equal(t, c.CheckStory(grounding.Sentence{Text: "I built pipelines like Capgemini Romania does.", Facts: []string{"E1.B1"}}, "E1"),
		"names Capgemini Romania, the company being applied to")
}

func TestAGapAnswerThatClaimsTheMissingSkillIsRefused(t *testing.T) {
	gap := grounding.InterviewStory{ID: "s4", Title: "Automating server setup", Entry: "E1",
		Situation: []grounding.Sentence{{Text: "At Verde Cloud servers were set up by hand.", Facts: []string{"E1", "E1.B2"}}},
		Task:      []grounding.Sentence{{Text: "I had to make their setup repeatable.", Facts: []string{"E1.B2"}}},
		Action: []grounding.Sentence{{Text: "I have not used it, so I automated server setup and configuration with scripts.", Facts: []string{"E1.B2"}},
			{Text: "I wrote Terraform modules for our servers.", Facts: []string{"E1.B2"}}},
		Result: []grounding.Sentence{{Text: "Server setup and configuration ran from scripts.", Facts: []string{"E1.B2"}}}}
	content, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Stories = append(a.Stories, gap)
		a.Questions[3].Story = "s4"
	})
	equal(t, refusals, []string{"story s4 action sentence 2: claims Terraform, which the profile does not show"})
	equal(t, content.Stories[3].Action, "I have not used it, so I automated server setup and configuration with scripts.")
	s4 := "s4"
	equal(t, content.Questions[3].Story, &s4)
	equal(t, content.Questions[3].Kind, "gap")

	claimed, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		gap.Action = gap.Action[1:]
		a.Stories = append(a.Stories, gap)
		a.Questions[3].Story = "s4"
	})
	equal(t, len(refusals), 2)
	equal(t, len(claimed.Stories), 3)
	equal(t, claimed.Missing[0].Question, "What is your experience with Terraform?")
	equal(t, claimed.Missing[0].About, "experience:r1")
}

func TestARoleStoryCitesOnlyItsOwnFacts(t *testing.T) {
	content, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Stories[0].Action = append(a.Stories[0].Action, grounding.Sentence{Text: "As a DevOps Engineer I also ran the on-call rota.", Facts: []string{"S1"}})
		a.Stories[1].Result = []grounding.Sentence{{Text: "I have 6 years of experience.", Facts: []string{"Y"}}}
	})
	equal(t, refusals, []string{"story s1 action sentence 2: cites S1, which is not about E1",
		"story s2 result sentence 1: cites Y, which is not about E2", "story s2: result is empty after the checks"})
	equal(t, content.Stories[0].Action, "I built and maintained the deployment pipelines for them.")
	equal(t, storyIDs(content), []string{"Deployment pipelines for internal services", "A home lab"})
}

func TestAWhyClaimsNothingItsFactsDoNotHold(t *testing.T) {
	content, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Questions[0].Why.Text = "The role automates deployment, and you built your pipelines with Jenkins."
		a.Questions[1].Why.Text = "You have run Snowflake before."
	})
	equal(t, refusals, []string{"question q1: why: names Jenkins, which the profile does not show",
		"question q2: why: claims Snowflake, which the profile does not show"})
	equal(t, content.Questions[1].Why, "The ad asks for Terraform modules and reusable deployment templates.")
	equal(t, content.Questions[1].Kind, "gap")

	related := interviewCatalogue(t, "en").WithEquivalents([]grounding.Equivalent{{Skill: "Terraform", Via: []string{"Bash"}, Category: "Infrastructure as Code"}})
	answer := recordedInterview(t)
	answer.Questions[3].Why = grounding.Sentence{Text: "The ad asks for Terraform modules, and you automate server setup with Bash scripts.", Facts: []string{"J8", "E1.B2"}}
	answer.Questions[4].Why = grounding.Sentence{Text: "You know Terraform through Bash.", Facts: []string{"J9"}}
	content, refusals = related.AssembleInterview(answer)
	equal(t, refusals, []string{"question q5: why: names Terraform, which the person knows only through Bash",
		"ask 2: names Terraform, which the person knows only through Bash"})
	equal(t, content.Questions[3].Why, "The ad asks for Terraform modules, and you automate server setup with Bash scripts.")
}

func TestATechnicalQuestionNamesOnlyWhatTheAdAsksFor(t *testing.T) {
	content, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Questions[4].Text = "How do you run Kubernetes clusters?"
		a.Questions[0].Text = "Have you worked with Kubernetes?"
		a.Questions[1].Text = "How do you write Terraform modules?"
	})
	equal(t, refusals, []string{"question q5: asks about Kubernetes, which the ad does not ask for"})
	equal(t, content.Questions[0].Text, "Have you worked with Kubernetes?")
	equal(t, content.Questions[1].Text, "How do you write Terraform modules?")
	equal(t, len(content.Questions), 5)
}

func TestAQuestionToAskMustCiteTheAdAndPassTheLetterChecks(t *testing.T) {
	content, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Ask[0].Facts = []string{"E1.B1"}
		a.Ask[1].Text = "I'm passionate about the platform, what comes first?"
		a.Ask = append(a.Ask, grounding.Sentence{Text: "Which team runs the Snowflake warehouses?", Facts: []string{"J5"}})
	})
	equal(t, refusals, []string{"ask 1: cites no J fact", `ask 2: says "passionate"`})
	equal(t, content.Ask, []string{"How do you track cost consumption on the platform today?", "Which team runs the Snowflake warehouses?"})
}

func TestAnItemOverItsEditLimitIsRefusedWhole(t *testing.T) {
	long := strings.Repeat("The home lab runs containers. ", 9)
	content, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Questions[0].Text = strings.Repeat("a", grounding.MaxQuestionText+1)
		a.Questions[1].Why.Text = strings.Repeat("b", grounding.MaxWhy+1)
		a.Stories[1].Title = strings.Repeat("c", grounding.MaxStoryTitle+1)
		a.Stories[2].Action = []grounding.Sentence{{Text: long, Facts: []string{"P1.B1"}}, {Text: long, Facts: []string{"P1.B1"}},
			{Text: long, Facts: []string{"P1.B1"}}, {Text: long, Facts: []string{"P1.B1"}}}
		a.Ask[0].Text = strings.Repeat("Which domain comes first ", 13) + "?"
		for len(a.Questions) <= grounding.MaxQuestions {
			a.Questions = append(a.Questions, a.Questions[4])
		}
	})
	equal(t, refusals, []string{"story s2: title over 120 characters", "story s3: action over 1000 characters",
		"question q1: over 300 characters", "question q2: why: over 500 characters", "question q5: over 12 questions", "ask 1: over 300 characters"})
	equal(t, storyIDs(content), []string{"Deployment pipelines for internal services"})
	equal(t, len(content.Questions), 10)
	equal(t, content.Questions[0].Text, "Tell us about a time you made sure a routine task really ran.")
	equal(t, content.Missing[0].About, "experience:r2")
	equal(t, content.Missing[3].Question, "What do you run outside work?")
	equal(t, content.Missing[3].About, "projects:p1")
	equal(t, len(content.Ask), 2)

	tooMany, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		for len(a.Stories) <= grounding.MaxStories {
			copied := a.Stories[0]
			copied.ID = "s" + string(rune('a'+len(a.Stories)))
			a.Stories = append(a.Stories, copied)
		}
		a.Stories = append(a.Stories, a.Stories[0], grounding.InterviewStory{ID: "s9", Entry: "E7"})
		for len(a.Ask) <= grounding.MaxAsks {
			a.Ask = append(a.Ask, a.Ask[0])
		}
		a.Questions[0].Kind = "trivia"
		a.Questions[1].Text = " "
		a.Questions[2].Why.Facts = []string{"J77"}
		a.Questions[3].Why.Text = ""
	})
	equal(t, len(tooMany.Stories), grounding.MaxStories)
	equal(t, len(tooMany.Ask), grounding.MaxAsks)
	for _, want := range []string{"over 6 stories", "story s1: its id is used twice", "story s9: over 6 stories", "over 6 questions to ask",
		"question q1: unknown kind trivia", "question q2: empty", "question q3: why: cites an unknown fact J77", "question q4: why: empty"} {
		if !strings.Contains(strings.Join(refusals, "\n"), want) {
			t.Fatalf("no %q in %v", want, refusals)
		}
	}
}

func TestARomanianPrepIsCheckedWithRomanianDecimals(t *testing.T) {
	answer := grounding.InterviewAnswer{
		Questions: []grounding.InterviewQuestion{{ID: "q1", Kind: "behavioral", Text: "Ce rulați în afara serviciului?",
			Why: grounding.Sentence{Text: "Rolul construiește și operează o platformă.", Facts: []string{"J2"}}, Story: "s1", Entry: "P1"}},
		Stories: []grounding.InterviewStory{{ID: "s1", Title: "Laboratorul de acasă", Entry: "P1",
			Situation: []grounding.Sentence{{Text: "Am un laborator acasă.", Facts: []string{"P1"}}},
			Task:      []grounding.Sentence{{Text: "Laboratorul rulează 12 containere.", Facts: []string{"P1.B1"}}},
			Action:    []grounding.Sentence{{Text: "Le administrez singur.", Facts: []string{"P1.B1"}}},
			Result: []grounding.Sentence{{Text: "Au o disponibilitate de 99,9%.", Facts: []string{"P1.B1"}},
				{Text: "Disponibilitatea a crescut la 99,95%.", Facts: []string{"P1.B1"}}}}},
		Ask: []grounding.Sentence{{Text: "Ce domenii de cunoaștere preia echipa mai întâi?", Facts: []string{"J2"}}},
	}
	content, refusals := interviewCatalogue(t, "ro").AssembleInterview(answer)
	equal(t, refusals, []string{"story s1 result sentence 2: names 99,95, which no cited fact holds"})
	equal(t, content.Stories[0].Result, "Au o disponibilitate de 99,9%.")
	equal(t, content.Ask, []string{"Ce domenii de cunoaștere preia echipa mai întâi?"})

	file := render.Interview{Header: sampleDocument(t), Language: "ro", Content: content}
	page, err := render.InterviewHTML(file, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<html lang="ro">`, "<h2>Întrebări probabile</h2>", "<h2>Poveștile tale</h2>", `<span class="label">Rezultatul:</span>`,
		"<h2>Întrebări pentru intervievator</h2>", `<span class="label">Răspunde cu:</span> Laboratorul de acasă`,
		`<p class="source">Sursa: Home lab: Runs 12 containers, uptime of 99.9%</p>`} {
		if !strings.Contains(page, want) {
			t.Fatalf("Romanian page lacks %q", want)
		}
	}
	raw, err := render.InterviewDOCX(file, "elegant")
	if err != nil {
		t.Fatal(err)
	}
	if document := docxPart(t, raw, "word/document.xml"); !strings.Contains(document, ">Situația: <") || !strings.Contains(document, ">Pregătire pentru interviu<") {
		t.Fatalf("Romanian DOCX: %s", document)
	}
}

func TestThePrepIsExportedWithTheCVsHeaderInEveryTemplate(t *testing.T) {
	content, _ := assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Ask[0].Text = "Which <Knowledge Domains> would the team onboard first?"
	})
	content.Sources["E1.B1"] = strings.Repeat("Built and maintained deployment pipelines. ", 4)
	file := render.Interview{Header: sampleDocument(t), Language: "en", Content: content}
	for _, template := range render.Templates {
		page, err := render.InterviewHTML(file, template)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"<title>Andrei Popescu – Interview prep</title>", "<h2>Likely questions</h2>", "<h2>Your stories</h2>",
			"<h2>Questions to ask</h2>", `<span class="label">Situation:</span> At Verde Cloud I work on internal services.`, `<span class="label">Why they ask:</span>`,
			"<li>Which &lt;Knowledge Domains&gt; would the team onboard first?</li>",
			`<p class="source">Source: DevOps Engineer at Verde Cloud: Built and maintained deployment pipelines. Built and maintained deployment pipel…</p>`,
			`<p class="source">Source: Home lab: Runs 12 containers, uptime of 99.9%</p>`} {
			if !strings.Contains(page, want) {
				t.Errorf("%s lacks %q", template, want)
			}
		}
		raw, err := render.InterviewDOCX(file, template)
		if err != nil {
			t.Fatal(err)
		}
		document := docxPart(t, raw, "word/document.xml")
		for _, want := range []string{">Andrei Popescu<", ">Likely questions<", ">Answer with: <", ">Result: <", "<w:i/>", "Which &lt;Knowledge Domains&gt;"} {
			if !strings.Contains(document, want) {
				t.Errorf("%s DOCX lacks %q", template, want)
			}
		}
	}
	bare := render.Interview{Header: models.CvDocument{Headline: "Engineer"}, Content: models.InterviewContent{}.NonNil()}
	if page, _ := render.InterviewHTML(bare, ""); !strings.Contains(page, "<title>Interview prep</title>") || strings.Contains(page, "<h2>") {
		t.Fatalf("an empty prep: %s", page)
	}
	if raw, err := render.InterviewDOCX(bare, ""); err != nil || !strings.Contains(docxPart(t, raw, "word/document.xml"), ">Engineer<") {
		t.Fatalf("an empty prep DOCX: %v", err)
	}
}

func interviewSource(t *testing.T) models.InterviewSource {
	t.Helper()
	cv := readyCv(t)
	return models.InterviewSource{Job: catalogJob(t, 0), Profile: richProfile(t), CV: &cv, Language: "en"}
}

func TestWriterWritesThePrepAndSaysWhyNot(t *testing.T) {
	store := &memoryAnalyses{kept: map[uuid.UUID]json.RawMessage{}}
	model := &fakeModel{replies: []modelReply{{output: analysisOutput}, {output: interviewOutput}}}
	prep := writer.New(model).KeepAnalyses(store).Interview(context.Background(), interviewSource(t))
	equal(t, prep.Status, models.InterviewReady)
	equal(t, prep.Model, "claude-sonnet-5-5")
	equal(t, prep.Refused, 0)
	equal(t, len(prep.Written.Questions), 6)
	equal(t, prep.Language, "en")
	equal(t, model.last.Task, "interview")
	equal(t, strings.Contains(model.last.System, "STAR"), true)
	equal(t, strings.Contains(model.last.Prompt, `"cv":{"name":"Andrei Popescu"`), true)

	source := interviewSource(t)
	source.CV.Tailoring.Close = []models.CloseSkill{{Skill: "Terraform", Via: []string{"Bash"}, Category: "Infrastructure as Code"}}
	again := &fakeModel{replies: []modelReply{{output: interviewOutput}}}
	if prep := writer.New(again).KeepAnalyses(store).Interview(context.Background(), source); prep.Status != models.InterviewReady ||
		!strings.Contains(again.last.Prompt, `"related":[{"skill":"Terraform","via":["Bash"]`) {
		t.Fatalf("the CV's close skills: %+v %s", prep, again.last.Prompt)
	}
	equal(t, again.calls, 1)

	equal(t, writer.New(nil).Interview(context.Background(), interviewSource(t)),
		models.InterviewPrep{JobID: source.Job.ID, Language: "en", Status: models.InterviewFailed, Reason: models.RulesOff})
	for _, tc := range []struct {
		replies []modelReply
		reason  string
	}{
		{[]modelReply{{err: claude.ErrNoToken}}, models.NoToken},
		{[]modelReply{{err: claude.ErrLoginNeeded}}, models.LoginNeeded},
		{[]modelReply{{output: analysisOutput}, {err: claude.ErrFailed}}, models.ClaudeFailed},
		{[]modelReply{{output: analysisOutput}, {output: json.RawMessage(`[]`)}, {output: json.RawMessage(`{"questions":[{"id":"q1","kind":"role","text":"Why?","why":{"text":"No reason.","facts":["E1"]}}]}`)}}, models.ClaudeFailed},
	} {
		prep := writer.New(&fakeModel{replies: tc.replies}).Interview(context.Background(), interviewSource(t))
		equal(t, prep.Status, models.InterviewFailed)
		equal(t, prep.Reason, tc.reason)
	}
	limited := &fakeModel{replies: []modelReply{{output: analysisOutput}, {err: &claude.LimitError{Until: time.Now().Add(time.Hour)}}}}
	w := writer.New(limited)
	equal(t, w.Interview(context.Background(), interviewSource(t)).Reason, models.UsageLimit)
	if prep := w.Interview(context.Background(), interviewSource(t)); prep.Reason != models.UsageLimit || prep.LimitUntil == nil {
		t.Fatalf("a known limit: %+v", prep)
	}
	equal(t, limited.calls, 2)
}

// memoryInterviews keeps interview preps in memory, one per tenant, job and language.
type memoryInterviews struct {
	mu   sync.Mutex
	kept map[uuid.UUID]*models.InterviewPrep
	fail error
}

func (m *memoryInterviews) find(ident identity.IdentityContext, match func(*models.InterviewPrep) bool) *models.InterviewPrep {
	for _, prep := range m.kept {
		if match(prep) {
			copied := *prep
			return &copied
		}
	}
	return nil
}

func (m *memoryInterviews) Interview(_ context.Context, ident identity.IdentityContext, jobID uuid.UUID, language string) (*models.InterviewPrep, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.find(ident, func(p *models.InterviewPrep) bool { return p.JobID == jobID && p.Language == language }), m.fail
}

func (m *memoryInterviews) InterviewByID(_ context.Context, ident identity.IdentityContext, id uuid.UUID) (*models.InterviewPrep, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.find(ident, func(p *models.InterviewPrep) bool { return *p.ID == id }), m.fail
}

func (m *memoryInterviews) StartInterview(_ context.Context, ident identity.IdentityContext, jobID uuid.UUID, language string) (*models.InterviewPrep, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	id, at := uuid.New(), time.Now()
	if found := m.find(ident, func(p *models.InterviewPrep) bool { return p.JobID == jobID && p.Language == language }); found != nil {
		id = *found.ID
	}
	prep := &models.InterviewPrep{ID: &id, JobID: jobID, Language: language, Status: models.InterviewWriting, UpdatedAt: &at}
	m.kept[id] = prep
	copied := *prep
	return &copied, nil
}

func (m *memoryInterviews) FinishInterview(_ context.Context, _ identity.IdentityContext, id uuid.UUID, prep models.InterviewPrep) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.kept[id]
	kept.Status, kept.Written, kept.Model, kept.Refused, kept.Reason, kept.LimitUntil = prep.Status, prep.Written, prep.Model, prep.Refused, prep.Reason, prep.LimitUntil
	return nil
}

func (m *memoryInterviews) EditInterview(_ context.Context, _ identity.IdentityContext, id uuid.UUID, edited models.InterviewContent) (*models.InterviewPrep, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept, ok := m.kept[id]
	if !ok || kept.Status != models.InterviewReady {
		return nil, nil
	}
	at := time.Now()
	kept.Edited, kept.EditedAt = &edited, &at
	copied := *kept
	return &copied, nil
}

func (m *memoryInterviews) DeleteInterview(_ context.Context, _ identity.IdentityContext, id uuid.UUID) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.kept[id]
	delete(m.kept, id)
	return ok, m.fail
}

// fakeInterviewWriter writes the recorded prep once released, in the language asked for.
type fakeInterviewWriter struct {
	t       *testing.T
	release chan struct{}
	state   models.WriterStatus
	sources []models.InterviewSource
}

func (f *fakeInterviewWriter) Status() models.WriterStatus { return f.state }

func (f *fakeInterviewWriter) Interview(_ context.Context, source models.InterviewSource) models.InterviewPrep {
	<-f.release
	f.sources = append(f.sources, source)
	content, _ := interviewCatalogue(f.t, source.Language).AssembleInterview(recordedInterview(f.t))
	return models.InterviewPrep{Status: models.InterviewReady, Model: "claude-sonnet-5-5", Refused: 1, Written: &models.InterviewWritten{InterviewContent: content}}
}

func interviewHarness(t *testing.T) (*cvHarness, *memoryInterviews, *fakeInterviewWriter, *services.CvService, http.Handler, chan struct{}) {
	t.Helper()
	h := &cvHarness{repo: newMemoryCvs(), sources: newFakeSources(t), printer: &fakePrinter{}}
	store := &memoryInterviews{kept: map[uuid.UUID]*models.InterviewPrep{}}
	author := &fakeInterviewWriter{t: t, release: make(chan struct{}), state: models.WriterStatus{State: "ok"}}
	service := services.NewCvService(h.repo, h.sources, h.printer, func() {}).WithInterviews(store, author)
	settled := make(chan struct{}, 4)
	service.OnProbeSettled(func() { settled <- struct{}{} })
	router := chi.NewRouter()
	routes.Register(router, routes.Deps{DB: okPinger{}, Cvs: service, Writer: writer.New(nil)})
	dev := identity.Dev()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		router.ServeHTTP(w, r.WithContext(identity.WithContext(r.Context(), dev)))
	})
	return h, store, author, service, handler, settled
}

func TestInterviewPrepThroughRoutes(t *testing.T) {
	h, store, author, _, handler, settled := interviewHarness(t)
	path := "/api/v1/jobs/" + jobID + "/interview-prep"
	status, none := testutil.Do(t, handler, http.MethodGet, path, nil)
	if status != http.StatusOK || none["status"] != "none" || none["id"] != nil || none["language"] != "en" || none["job_id"] != jobID ||
		len(none["questions"].([]any)) != 0 || len(none["sources"].(map[string]any)) != 0 || none["edited_at"] != nil {
		t.Fatalf("none yet: %d %v", status, none)
	}
	for _, tc := range []struct {
		method, path string
		body         any
		field        string
	}{
		{http.MethodGet, path + "?language=de", nil, "language"},
		{http.MethodPost, path, map[string]any{"language": "fr"}, "language"},
		{http.MethodPost, "/api/v1/jobs/nope/interview-prep", nil, "job_id"},
		{http.MethodGet, "/api/v1/jobs/nope/interview-prep", nil, "job_id"},
	} {
		if status, body := testutil.Do(t, handler, tc.method, tc.path, tc.body); status != http.StatusUnprocessableEntity || errorField(body) != tc.field {
			t.Fatalf("%s %s: %d %v", tc.method, tc.path, status, body)
		}
	}
	if status, _ := testutil.Do(t, handler, http.MethodPost, path, "{"); status != http.StatusUnprocessableEntity {
		t.Fatalf("bad JSON: %d", status)
	}
	if status, _ := testutil.Do(t, handler, http.MethodPost, "/api/v1/jobs/"+uuid.NewString()+"/interview-prep", nil); status != http.StatusNotFound {
		t.Fatalf("unknown job: %d", status)
	}

	_, cv := testutil.Do(t, handler, http.MethodPost, cvsPath, map[string]any{"job_id": jobID})
	h.repo.ready(t, cv["id"].(string))
	var id string
	for range 2 {
		status, body := testutil.Do(t, handler, http.MethodPost, path, nil)
		if status != http.StatusAccepted || body["status"] != "writing" || body["id"] == nil || (id != "" && body["id"] != id) {
			t.Fatalf("writing: %d %v", status, body)
		}
		id = body["id"].(string)
	}
	close(author.release)
	<-settled
	equal(t, len(author.sources), 1)
	equal(t, author.sources[0].CV.ID.String(), cv["id"])
	equal(t, author.sources[0].Profile.Name, "Andrei Popescu")
	status, ready := testutil.Do(t, handler, http.MethodGet, path+"?language=en", nil)
	if status != http.StatusOK || ready["status"] != "ready" || ready["id"] != id || ready["model"] != "claude-sonnet-5-5" || ready["refused"] != float64(1) ||
		len(ready["questions"].([]any)) != 6 || len(ready["stories"].([]any)) != 3 || len(ready["missing"].([]any)) != 3 || ready["updated_at"] == nil ||
		ready["sources"].(map[string]any)["J8"] == nil {
		t.Fatalf("ready: %d %v", status, ready)
	}
	if _, file := ready["file_name"]; file {
		t.Fatal("the file's header and name stay out of the API")
	}

	edit := path[:len("/api/v1/")] + "interview-prep/" + id
	for _, tc := range []struct {
		body  map[string]any
		field string
	}{
		{map[string]any{"questions": []map[string]any{{"id": "q9", "text": "Why?"}}}, "questions"},
		{map[string]any{"questions": []map[string]any{{"id": "q1", "text": "Why?"}, {"id": "q1", "text": "Again?"}}}, "questions"},
		{map[string]any{"questions": []map[string]any{{"id": "q1", "text": strings.Repeat("a", 301)}}}, "questions"},
		{map[string]any{"questions": []map[string]any{{"id": "q1", "text": "Why?", "why": strings.Repeat("a", 501)}}}, "questions"},
		{map[string]any{"questions": []map[string]any{{"id": "q1", "text": "  "}}}, "questions"},
		{map[string]any{"questions": make([]map[string]any, 13)}, "questions"},
		{map[string]any{"stories": []map[string]any{{"id": "s7", "title": "T"}}}, "stories"},
		{map[string]any{"stories": []map[string]any{{"id": "s1", "title": strings.Repeat("a", 121)}}}, "stories"},
		{map[string]any{"stories": []map[string]any{{"id": "s1", "title": "T", "result": strings.Repeat("a", 1001)}}}, "stories"},
		{map[string]any{"stories": make([]map[string]any, 7)}, "stories"},
		{map[string]any{"ask": []string{strings.Repeat("a", 301)}}, "ask"},
		{map[string]any{"ask": []string{"1", "2", "3", "4", "5", "6", "7"}}, "ask"},
	} {
		if status, body := testutil.Do(t, handler, http.MethodPut, edit, tc.body); status != http.StatusUnprocessableEntity || errorField(body) != tc.field {
			t.Fatalf("%v: %d %v", tc.body, status, body)
		}
	}
	if status, _ := testutil.Do(t, handler, http.MethodPut, edit, "{"); status != http.StatusUnprocessableEntity {
		t.Fatalf("bad JSON: %d", status)
	}
	status, edited := testutil.Do(t, handler, http.MethodPut, edit, map[string]any{
		"questions": []map[string]any{{"id": "q3", "text": " My own question? ", "why": "Mine."}, {"id": "q1", "text": "First?", "why": ""}},
		"stories":   []map[string]any{{"id": "s1", "title": "My title", "situation": "S", "task": "T", "action": "A", "result": "R"}},
		"ask":       []string{" Mine? ", " "},
	})
	questions, _ := edited["questions"].([]any)
	if status != http.StatusOK || edited["edited_at"] == nil || len(questions) != 2 || len(edited["stories"].([]any)) != 1 ||
		len(edited["ask"].([]any)) != 1 || edited["ask"].([]any)[0] != "Mine?" || len(edited["missing"].([]any)) != 3 {
		t.Fatalf("edited: %d %v", status, edited)
	}
	first, second := questions[0].(map[string]any), questions[1].(map[string]any)
	if first["id"] != "q3" || first["text"] != "My own question?" || first["story"] != nil || first["kind"] != "behavioral" ||
		second["id"] != "q1" || second["story"] != "s1" || second["why"] != "" {
		t.Fatalf("ids, order and story links: %v", questions)
	}
	if story := edited["stories"].([]any)[0].(map[string]any); story["title"] != "My title" || story["from"] != "DevOps Engineer at Verde Cloud" || story["result"] != "R" {
		t.Fatalf("story: %v", story)
	}
	if status, body := testutil.Do(t, handler, http.MethodPut, edit, map[string]any{"questions": []map[string]any{{"id": "q2", "text": "Gone?"}}}); status != http.StatusUnprocessableEntity {
		t.Fatalf("a question removed by an edit is unknown: %d %v", status, body)
	}
	if _, again := testutil.Do(t, handler, http.MethodGet, path, nil); again["edited_at"] == nil || len(again["questions"].([]any)) != 2 {
		t.Fatalf("GET returns the edits: %v", again)
	}

	file := edit + "/file"
	for _, tc := range []struct{ query, contentType, name, prefix string }{
		{"?format=pdf&template=modern", "application/pdf", "Andrei_Popescu_Interview_Capgemini_Romania.pdf", "%PDF"},
		{"?format=docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "Andrei_Popescu_Interview_Capgemini_Romania.docx", "PK"},
	} {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, file+tc.query, nil))
		if res.Code != http.StatusOK || res.Header().Get("Content-Type") != tc.contentType ||
			res.Header().Get("Content-Disposition") != `attachment; filename=`+tc.name || !strings.HasPrefix(res.Body.String(), tc.prefix) {
			t.Fatalf("%s: %d %v", tc.query, res.Code, res.Header())
		}
	}
	if !strings.Contains(h.printer.page, "My own question?") || !strings.Contains(h.printer.page, "Carlito") || !strings.Contains(h.printer.page, "andrei@example.com") {
		t.Fatalf("the printer gets the edited prep with the CV's header in its template: %q", h.printer.page)
	}
	for _, tc := range []struct{ query, field string }{{"?format=txt", "format"}, {"?format=pdf&template=fancy", "template"}} {
		if status, body := testutil.Do(t, handler, http.MethodGet, file+tc.query, nil); status != http.StatusUnprocessableEntity || errorField(body) != tc.field {
			t.Fatalf("%s: %d %v", tc.query, status, body)
		}
	}
	h.printer.err = errors.New("down")
	if status, _ := testutil.Do(t, handler, http.MethodGet, file+"?format=pdf", nil); status == http.StatusOK {
		t.Fatal("a printer failure fails")
	}

	author.release = make(chan struct{})
	if status, body := testutil.Do(t, handler, http.MethodPost, path, map[string]any{"language": "en"}); status != http.StatusAccepted ||
		body["id"] != id || body["edited_at"] != nil || len(body["questions"].([]any)) != 0 {
		t.Fatalf("writing again replaces the prep and its edits: %d %v", status, body)
	}
	if status, _ := testutil.Do(t, handler, http.MethodPut, edit, map[string]any{}); status != http.StatusConflict {
		t.Fatalf("an edit while writing: %d", status)
	}
	if status, _ := testutil.Do(t, handler, http.MethodGet, file+"?format=docx", nil); status != http.StatusConflict {
		t.Fatalf("a file while writing: %d", status)
	}
	close(author.release)
	<-settled
	if _, body := testutil.Do(t, handler, http.MethodGet, path, nil); body["status"] != "ready" || body["edited_at"] != nil {
		t.Fatalf("rewritten: %v", body)
	}

	status, ro := testutil.Do(t, handler, http.MethodPost, path, map[string]any{"language": "ro"})
	if status != http.StatusAccepted || ro["language"] != "ro" || ro["id"] == id {
		t.Fatalf("one prep per language: %d %v", status, ro)
	}
	<-settled
	equal(t, author.sources[2].Language, "ro")

	parsed := uuid.MustParse(id)
	store.mu.Lock()
	old := time.Now().Add(-time.Hour)
	store.kept[parsed].Status, store.kept[parsed].UpdatedAt = models.InterviewWriting, &old
	store.mu.Unlock()
	if _, body := testutil.Do(t, handler, http.MethodGet, path, nil); body["status"] != "failed" || body["reason"] != "claude_failed" {
		t.Fatalf("left writing by a stopped service: %v", body)
	}

	if status, _ := testutil.Do(t, handler, http.MethodDelete, edit, nil); status != http.StatusNoContent {
		t.Fatalf("DELETE: %d", status)
	}
	unknown := "/api/v1/interview-prep/" + uuid.NewString()
	for _, tc := range []struct {
		method, path string
		body         any
	}{{http.MethodDelete, edit, nil}, {http.MethodPut, unknown, map[string]any{}}, {http.MethodGet, unknown + "/file?format=pdf", nil}, {http.MethodDelete, unknown, nil}} {
		if status, _ := testutil.Do(t, handler, tc.method, tc.path, tc.body); status != http.StatusNotFound {
			t.Fatalf("%s %s: %d", tc.method, tc.path, status)
		}
	}
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		if status, _ := testutil.Do(t, handler, method, "/api/v1/interview-prep/nope", map[string]any{}); status != http.StatusUnprocessableEntity {
			t.Fatalf("%s bad id: %d", method, status)
		}
	}
	if status, _ := testutil.Do(t, handler, http.MethodGet, "/api/v1/interview-prep/nope/file", nil); status != http.StatusUnprocessableEntity {
		t.Fatal("bad id on the file")
	}
	store.fail = errors.New("down")
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if status, _ := testutil.Do(t, handler, method, path, nil); status == http.StatusOK || status == http.StatusAccepted {
			t.Fatalf("%s: a store failure fails", method)
		}
	}
	if status, _ := testutil.Do(t, handler, http.MethodDelete, "/api/v1/interview-prep/"+ro["id"].(string), nil); status == http.StatusNoContent {
		t.Fatal("a delete failure fails")
	}
}

func TestInterviewPrepWithoutClaudeOrACompleteProfile(t *testing.T) {
	h, _, author, _, handler, _ := interviewHarness(t)
	path := "/api/v1/jobs/" + jobID + "/interview-prep"
	until := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	for _, state := range []models.WriterStatus{{State: "off"}, {State: "no_token"}, {State: "usage_limit", LimitUntil: &until}} {
		author.state = state
		status, body := testutil.Do(t, handler, http.MethodPost, path, map[string]any{"language": "ro"})
		if status != http.StatusAccepted || body["status"] != "failed" || body["reason"] != state.State || body["id"] != nil || body["language"] != "ro" {
			t.Fatalf("%s: %d %v", state.State, status, body)
		}
		if state.LimitUntil != nil && body["limit_until"] != until.Format(time.RFC3339) {
			t.Fatalf("limit_until: %v", body)
		}
	}
	if _, body := testutil.Do(t, handler, http.MethodGet, path+"?language=ro", nil); body["status"] != "none" {
		t.Fatalf("a refusal at once keeps nothing: %v", body)
	}

	h.sources.jobErr = apperrors.NewDependencyUnavailable("jobs")
	if status, _ := testutil.Do(t, handler, http.MethodPost, path, nil); status != http.StatusServiceUnavailable {
		t.Fatalf("jobs down: %d", status)
	}
	h.sources.jobErr, h.sources.profileErr = nil, apperrors.NewDependencyUnavailable("profile")
	if status, _ := testutil.Do(t, handler, http.MethodPost, path, nil); status != http.StatusServiceUnavailable {
		t.Fatalf("profile down: %d", status)
	}
	h.sources.profileErr, h.sources.profile = nil, models.Profile{Name: "Ana"}
	status, body := testutil.Do(t, handler, http.MethodPost, path, nil)
	envelope, _ := body["error"].(map[string]any)
	details, _ := envelope["context"].(map[string]any)
	if status != http.StatusConflict || details["reason"] != "profile_incomplete" {
		t.Fatalf("incomplete: %d %v", status, body)
	}

	bare, _ := newCvHarness(t)
	_, plain := bare, bare.handler(func() *identity.IdentityContext { dev := identity.Dev(); return &dev }())
	if _, body := testutil.Do(t, plain, http.MethodGet, path, nil); body["status"] != "none" {
		t.Fatalf("no store: %v", body)
	}
	if _, body := testutil.Do(t, plain, http.MethodPost, path, nil); body["status"] != "failed" || body["reason"] != "off" {
		t.Fatalf("no writer: %v", body)
	}
	if status, _ := testutil.Do(t, plain, http.MethodDelete, "/api/v1/interview-prep/"+uuid.NewString(), nil); status != http.StatusNotFound {
		t.Fatalf("no store, nothing to delete: %d", status)
	}
	anonymous := bare.handler(nil)
	if status, _ := testutil.Do(t, anonymous, http.MethodGet, path, nil); status != http.StatusUnauthorized {
		t.Fatalf("signed out: %d", status)
	}
	prep := "/api/v1/interview-prep/" + uuid.NewString()
	for _, tc := range []struct{ method, path string }{{http.MethodPost, path}, {http.MethodPut, prep}, {http.MethodGet, prep + "/file?format=pdf"}, {http.MethodDelete, prep}} {
		if status, _ := testutil.Do(t, anonymous, tc.method, tc.path, map[string]any{}); status != http.StatusUnauthorized {
			t.Fatalf("signed out %s %s: %d", tc.method, tc.path, status)
		}
	}
}
