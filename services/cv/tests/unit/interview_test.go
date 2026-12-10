package unit_test

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"cv/internal/claude"
	"cv/internal/cvdoc"
	"cv/internal/grounding"
	"cv/internal/models"
	"cv/internal/render"
	"cv/internal/writer"
)

// interviewOutput is tests/testdata/agents/interview.json, a recorded prep for the sample profile and the first seed job,
// with the stories of storiesOutput as its bank: every sentence rests on the facts it cites.
var interviewOutput = readAgent("interview.json")

// storiesOutput is tests/testdata/agents/stories.json, a recorded story bank for the sample profile with its project.
var storiesOutput = readAgent("stories.json")

func readAgent(name string) json.RawMessage {
	raw, err := os.ReadFile("../testdata/agents/" + name)
	if err != nil {
		panic(err)
	}
	return raw
}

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

// sampleBank is the recorded bank as kept: its stories with ids, as the catalogue of a prep holds them.
func sampleBank(t *testing.T) []models.Story {
	t.Helper()
	answer, err := grounding.ParseStories(storiesOutput)
	if err != nil {
		t.Fatal(err)
	}
	stories, refusals := grounding.Build(richProfile(t), cvdoc.Job{}, request(), now).AssembleStories(answer, grounding.MaxBankStories)
	equal(t, refusals, []string{})
	for i := range stories {
		stories[i].ID = uuid.New()
	}
	return stories
}

func assembleWith(t *testing.T, change func(*grounding.InterviewAnswer)) (models.InterviewContent, []string) {
	t.Helper()
	answer := recordedInterview(t)
	change(&answer)
	return interviewCatalogue(t, "en").AssembleInterview(answer, grounding.Prep{Round: models.RoundFinal, Bank: sampleBank(t)})
}

func ptr(value string) *string { return &value }

func TestACleanPrepKeepsEverythingAndMapsTheBank(t *testing.T) {
	answer := recordedInterview(t)
	bank := sampleBank(t)
	content, refusals := interviewCatalogue(t, "en").AssembleInterview(answer, grounding.Prep{Round: models.RoundFinal, Bank: bank})
	equal(t, refusals, []string{})
	equal(t, content.Pitch, []string{"I am a DevOps Engineer at Verde Cloud, where I build and maintain deployment pipelines for internal services.",
		"Before that I maintained the servers and user accounts of a small office at Bonbon Labs.",
		"This role automates deployment through CI/CD pipelines, which is my current work."})
	equal(t, len(content.Questions), 6)
	equal(t, content.Questions[0], models.InterviewQuestion{ID: "q1", Kind: "role", Source: "ad", Text: "Tell us about the delivery work you do today.",
		Why:    "The role automates deployment through CI/CD pipelines, which is your current work.",
		Answer: []string{"I build and maintain the deployment pipelines for the internal services at Verde Cloud."}, Story: ptr(bank[0].ID.String()),
		Fit: "strong", Facts: []string{"J6", "E1.B1"}})
	equal(t, content.Questions[1].Fit, "partial")
	equal(t, content.Questions[2].Source, "round")
	equal(t, content.Questions[2].Facts, []string{})
	equal(t, len(content.Questions[2].Answer), 2)
	equal(t, *content.Questions[2].Story, bank[1].ID.String())
	equal(t, content.Questions[3].Story, (*string)(nil))
	equal(t, content.Questions[3].Fit, "none")
	equal(t, content.Questions[4].Answer, []string{})
	equal(t, *content.Questions[5].Story, bank[2].ID.String())
	equal(t, content.Stories, []models.InterviewStory{})
	equal(t, content.Ask, []string{"Which Knowledge Domains would the team onboard first?",
		"How is the work on Terraform modules split across the team?", "How do you track cost consumption on the platform today?"})
	equal(t, content.Missing, []models.InterviewMissing{
		{Question: "What is your experience with Terraform?", About: "experience:r1", Hint: "Whether you have written infrastructure as code in any tool, and where."},
		{Question: "How do you monitor services?", About: "experience:r1", Hint: "What you watched and how you were alerted."},
		{Question: "How have you worked with Snowflake?", About: "", Hint: "Any work with a data warehouse."}})
	equal(t, content.Sources["J8"], "Develop and maintain Terraform modules and reusable deployment templates.")
	equal(t, content.Sources["E2.B2"], "Set up backups and checked that they ran every night, restored every test backup within an hour.")
	equal(t, content.Sources["P1.B1"], "Runs 12 containers, uptime of 99.9%.")

	var schema map[string]any
	if err := json.Unmarshal([]byte(grounding.InterviewSchema()), &schema); err != nil {
		t.Fatal(err)
	}
	if _, err := grounding.ParseInterview(json.RawMessage(`[]`)); err == nil {
		t.Fatal("a prep is an object")
	}
	if strings.Contains(grounding.InterviewSystem, "{{") || !strings.Contains(grounding.InterviewSystem, "`technical`, peers") {
		t.Fatal("the prompt keeps a placeholder or lacks the rounds")
	}
	for _, cliche := range cvdoc.LetterCliches {
		if !strings.Contains(grounding.InterviewSystem, `"`+cliche+`"`) {
			t.Fatalf("interview prompt does not forbid %q", cliche)
		}
	}
	prompt := interviewCatalogue(t, "ro").WithRefused([]string{"I led a team of 20."}).InterviewPrompt(nil, engineJob(t, 0), nil,
		grounding.Prep{Round: models.RoundHR, Bank: bank})
	for _, want := range []string{`"language":"ro"`, `"round":"hr"`, `"cv":null`, `"missing":["Snowflake","Terraform","Infrastructure as Code","RBAC"]`,
		`"id":"J8"`, `"related":[]`, `"bank":[{"id":"b1","title":"Deployment pipelines for internal services","entry":"E1","topics":["delivery","ownership"]`,
		`"reflection":"I keep the pipelines as the one way the internal services reach production."`, `"refused":["I led a team of 20."]`} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt lacks %s: %s", want, prompt)
		}
	}
	if bare := interviewCatalogue(t, "en").InterviewPrompt(nil, engineJob(t, 0), nil, grounding.Prep{Round: "other"}); !strings.Contains(bare, `"bank":[]`) ||
		strings.Contains(bare, `"refused"`) {
		t.Fatalf("a prep without a bank or refusals: %s", bare)
	}
}

func TestThePitchIsOnlyInHRAndFinalPrepsOfTwoToFiveSentences(t *testing.T) {
	for _, round := range []string{models.RoundTechnical, models.RoundManager, models.RoundOther} {
		content, refusals := interviewCatalogue(t, "en").AssembleInterview(recordedInterview(t), grounding.Prep{Round: round, Bank: sampleBank(t)})
		equal(t, refusals, []string{"pitch: only an hr or final prep holds one"})
		equal(t, content.Pitch, []string{})
	}
	content, refusals := interviewCatalogue(t, "en").AssembleInterview(recordedInterview(t), grounding.Prep{Round: models.RoundHR, Bank: sampleBank(t)})
	equal(t, len(content.Pitch), 3)
	equal(t, len(refusals), 0)

	short, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Pitch[1].Text = "I cut the deploy time by 50%."
		a.Pitch = a.Pitch[:2]
	})
	equal(t, refusals, []string{"pitch sentence 2: names 50, which no cited fact holds", "pitch: fewer than 2 sentences left"})
	equal(t, short.Pitch, []string{})

	long, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Pitch = append(a.Pitch, a.Pitch...)
	})
	equal(t, refusals, []string{"pitch sentence 6: over 5 sentences"})
	equal(t, len(long.Pitch), 5)

}

func TestAnAnswerSentenceThatFailsIsDroppedAndAnEmptyAnswerKeepsItsQuestion(t *testing.T) {
	content, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Questions[0].Answer = append(a.Questions[0].Answer, grounding.Sentence{Text: "I cut the deploy time by 50%.", Facts: []string{"E1.B1"}},
			grounding.Sentence{Text: "I am passionate about pipelines.", Facts: []string{"E1.B1"}})
		a.Questions[5].Answer = []grounding.Sentence{{Text: "I run Kubernetes at home.", Facts: []string{"P1.B1"}}}
		for len(a.Questions[2].Answer) <= grounding.MaxAnswer {
			a.Questions[2].Answer = append(a.Questions[2].Answer, a.Questions[2].Answer[0])
		}
	})
	equal(t, refusals, []string{"question q1 answer sentence 2: names 50, which no cited fact holds", `question q1 answer sentence 3: says "passionate"`,
		"question q3 answer sentence 6: over 5 sentences", "question q6 answer sentence 1: names Kubernetes, which the profile does not show"})
	equal(t, content.Questions[0].Answer, []string{"I build and maintain the deployment pipelines for the internal services at Verde Cloud."})
	equal(t, len(content.Questions[2].Answer), grounding.MaxAnswer)
	equal(t, content.Questions[5].Answer, []string{})
	equal(t, content.Questions[5].Text, "What do you run outside work?")
	equal(t, len(content.Questions), 6)
}

func TestAQuestionsSourceDecidesWhatItsWhyMustCite(t *testing.T) {
	content, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Questions[0].Why = grounding.Sentence{Text: "Interviewers ask about delivery.", Facts: []string{"E1.B1"}}
		a.Questions[2].Why.Text = "Interviewers often ask about the 40 services you run."
		a.Questions[5].Why.Text = "Interviewers often ask about Snowflake."
		a.Questions[1].Source = "reported"
	})
	equal(t, refusals, []string{"question q1: why: cites no J fact", "question q2: unknown source reported",
		"question q3: why: names 40, which no cited fact holds", "question q6: why: claims Snowflake, which the profile does not show"})
	equal(t, len(content.Questions), 2)
	equal(t, content.Questions[0].Text, "What is your experience with Terraform?")

	kept, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Questions[2].Why = grounding.Sentence{Text: "Interviewers ask about your home lab, which runs 12 containers.", Facts: []string{"P1.B1"}}
	})
	equal(t, refusals, []string{})
	equal(t, kept.Questions[2].Facts, []string{"P1.B1"})
}

func TestAStoryOutsideTheBankOrWithoutAFitIsDropped(t *testing.T) {
	content, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Questions[0].Story = "b9"
		a.Questions[1].Fit = "none"
		a.Questions[2].Fit = "great"
		a.Questions[5].Story = " b3 "
	})
	equal(t, refusals, []string{"question q1: story b9 is not in the bank", "question q2: story b1 fits none", "question q3: story b2 fits great"})
	for _, i := range []int{0, 1, 2} {
		equal(t, content.Questions[i].Story, (*string)(nil))
		equal(t, content.Questions[i].Fit, "none")
	}
	equal(t, content.Questions[5].Fit, "strong")
	equal(t, content.Missing[0], models.InterviewMissing{Question: "Tell us about the delivery work you do today.", About: "experience:r1",
		Hint: "How often the pipelines ran."})
	equal(t, len(content.Missing), 6)

	alone, _ := interviewCatalogue(t, "en").AssembleInterview(recordedInterview(t), grounding.Prep{Round: models.RoundFinal})
	for _, question := range alone.Questions {
		equal(t, question.Story, (*string)(nil))
	}
}

func TestARefusedClaimIsNeverWrittenInAPrep(t *testing.T) {
	c := interviewCatalogue(t, "en").WithRefused([]string{" i BUILD and maintain the deployment pipelines for the internal services, at Verde Cloud ",
		"Before that I maintained the servers and user accounts of a small office at Bonbon Labs.", "", "...", "I BUILD and maintain the deployment pipelines for the internal services at Verde Cloud!"})
	equal(t, c.Refused, []string{"i BUILD and maintain the deployment pipelines for the internal services, at Verde Cloud",
		"Before that I maintained the servers and user accounts of a small office at Bonbon Labs."})
	content, refusals := c.AssembleInterview(recordedInterview(t), grounding.Prep{Round: models.RoundHR, Bank: sampleBank(t)})
	equal(t, refusals, []string{"pitch sentence 2: is a claim the person refused", "question q1 answer sentence 1: is a claim the person refused"})
	equal(t, len(content.Pitch), 2)
	equal(t, content.Questions[0].Answer, []string{})
	equal(t, grounding.Fold("  Hello,   WORLD — ok?! "), "hello world ok")
	equal(t, grounding.Fold("Am lucrat 2,5 ani în Iași."), "am lucrat 2 5 ani în iași")
}

func TestAWhyAndAQuestionClaimNothingTheirFactsDoNotHold(t *testing.T) {
	content, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Questions[0].Why.Text = "The role automates deployment, and you built your pipelines with Jenkins."
		a.Questions[1].Why.Text = "You have run Snowflake before."
		a.Questions[3].Why.Text = "The ad asks for Terraform modules for 40 teams."
		a.Questions[4].Text = "How do you monitor 30 services?"
	})
	equal(t, refusals, []string{"question q1: why: names Jenkins, which the profile does not show",
		"question q2: why: claims Snowflake, which the profile does not show", "question q4: why: names 40, which no cited fact holds",
		"question q5: names 30, which no cited fact holds"})
	equal(t, len(content.Questions), 2)

	related := interviewCatalogue(t, "en").WithEquivalents([]grounding.Equivalent{{Skill: "Terraform", Via: []string{"Bash"}, Category: "Infrastructure as Code"}})
	answer := recordedInterview(t)
	answer.Questions[3].Why = grounding.Sentence{Text: "The ad asks for Terraform modules, and you automate server setup with Bash scripts.", Facts: []string{"J8", "E1.B2"}}
	answer.Questions[4].Why = grounding.Sentence{Text: "You know Terraform through Bash.", Facts: []string{"J9"}}
	content, refusals = related.AssembleInterview(answer, grounding.Prep{Round: models.RoundFinal, Bank: sampleBank(t)})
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

func TestAnItemOverItsLimitIsRefusedWhole(t *testing.T) {
	content, refusals := assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Questions[0].Text = strings.Repeat("a", grounding.MaxQuestionText+1)
		a.Questions[1].Why.Text = strings.Repeat("b", grounding.MaxWhy+1)
		a.Ask[0].Text = strings.Repeat("Which domain comes first ", 13) + "?"
		for len(a.Questions) <= grounding.MaxQuestions {
			a.Questions = append(a.Questions, a.Questions[4])
		}
		for len(a.Ask) <= grounding.MaxAsks {
			a.Ask = append(a.Ask, a.Ask[1])
		}
	})
	for _, want := range []string{"question q1: over 300 characters", "question q2: why: over 500 characters", "question q5: over 12 questions",
		"ask 1: over 300 characters", "ask 7: over 6 questions to ask"} {
		if !strings.Contains(strings.Join(refusals, "\n"), want) {
			t.Fatalf("no %q in %v", want, refusals)
		}
	}
	equal(t, len(content.Questions), 10)
	equal(t, content.Questions[0].Text, "Tell us about a time you made sure a routine task really ran.")
	equal(t, len(content.Ask), 5)

	_, refusals = assembleWith(t, func(a *grounding.InterviewAnswer) {
		a.Questions[0].Kind = "trivia"
		a.Questions[1].Text = " "
		a.Questions[2].Why.Facts = []string{"J77"}
		a.Questions[3].Why.Text = ""
	})
	equal(t, refusals[:4], []string{"question q1: unknown kind trivia", "question q2: empty", "question q3: why: cites an unknown fact J77", "question q4: why: empty"})
}

func TestARomanianPrepIsCheckedWithRomanianDecimals(t *testing.T) {
	answer := grounding.InterviewAnswer{
		Pitch: []grounding.Sentence{{Text: "Lucrez ca DevOps Engineer la Verde Cloud.", Facts: []string{"E1"}},
			{Text: "Acasă am un laborator cu o disponibilitate de 99,9%.", Facts: []string{"P1", "P1.B1"}}},
		Questions: []grounding.InterviewQuestion{{ID: "q1", Kind: "behavioral", Source: "round", Text: "Ce rulați în afara serviciului?",
			Why: grounding.Sentence{Text: "Intervievatorii întreabă des ce construiești în timpul liber."}, Story: "b3", Fit: "strong", Entry: "P1",
			Answer: []grounding.Sentence{{Text: "Laboratorul meu rulează 12 containere.", Facts: []string{"P1.B1"}},
				{Text: "Disponibilitatea a crescut la 99,95%.", Facts: []string{"P1.B1"}}}}},
		Ask: []grounding.Sentence{{Text: "Ce domenii de cunoaștere preia echipa mai întâi?", Facts: []string{"J2"}}},
	}
	bank := sampleBank(t)
	content, refusals := interviewCatalogue(t, "ro").AssembleInterview(answer, grounding.Prep{Round: models.RoundFinal, Bank: bank})
	equal(t, refusals, []string{"question q1 answer sentence 2: names 99,95, which no cited fact holds"})
	equal(t, content.Questions[0].Answer, []string{"Laboratorul meu rulează 12 containere."})
	equal(t, len(content.Pitch), 2)

	file := render.Interview{Header: sampleDocument(t), Language: "ro", Content: content, Bank: bank}
	page, err := render.InterviewHTML(file, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<html lang="ro">`, "<h2>Prezentarea ta</h2>", "<h2>Întrebări probabile</h2>", "<h2>Întrebări pentru intervievator</h2>",
		`<span class="label">Răspunsul tău:</span> Laboratorul meu rulează 12 containere.`, `<span class="label">Răspunde cu:</span> A home lab`} {
		if !strings.Contains(page, want) {
			t.Fatalf("Romanian page lacks %q: %s", want, page)
		}
	}
	raw, err := render.InterviewDOCX(file, "elegant")
	if err != nil {
		t.Fatal(err)
	}
	if document := docxPart(t, raw, "word/document.xml"); !strings.Contains(document, ">Răspunsul tău: <") || !strings.Contains(document, ">Prezentarea ta<") {
		t.Fatalf("Romanian DOCX: %s", document)
	}
}

func TestThePrepIsExportedWithTheCVsHeaderInEveryTemplate(t *testing.T) {
	answer := recordedInterview(t)
	answer.Ask[0].Text = "Which <Knowledge Domains> would the team onboard first?"
	bank := sampleBank(t)
	content, _ := interviewCatalogue(t, "en").AssembleInterview(answer, grounding.Prep{Round: models.RoundFinal, Bank: bank})
	file := render.Interview{Header: sampleDocument(t), Language: "en", Content: content, Bank: bank}
	for _, template := range render.Templates {
		page, err := render.InterviewHTML(file, template)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"<title>Andrei Popescu – Interview prep</title>", "<h2>Your pitch</h2>", "<h2>Likely questions</h2>",
			"<h2>Questions to ask</h2>", `<span class="label">Why they ask:</span>`,
			`<span class="label">Your answer:</span> I build and maintain the deployment pipelines for the internal services at Verde Cloud.`,
			`<span class="label">Answer with:</span> Deployment pipelines for internal services`,
			"<li>Which &lt;Knowledge Domains&gt; would the team onboard first?</li>"} {
			if !strings.Contains(page, want) {
				t.Errorf("%s lacks %q", template, want)
			}
		}
		raw, err := render.InterviewDOCX(file, template)
		if err != nil {
			t.Fatal(err)
		}
		document := docxPart(t, raw, "word/document.xml")
		for _, want := range []string{">Andrei Popescu<", ">Your pitch<", ">Likely questions<", ">Your answer: <", ">Answer with: <", "Which &lt;Knowledge Domains&gt;"} {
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

	story := "s1"
	first := models.InterviewContent{Questions: []models.InterviewQuestion{{ID: "q1", Kind: "role", Text: "Why?", Story: &story}},
		Stories: []models.InterviewStory{{ID: "s1", Title: "Pipelines", From: "DevOps Engineer at Verde Cloud", Situation: "S", Task: "T", Action: "A", Result: "R",
			Facts: []string{"E1.B1"}}}, Sources: map[string]string{"E1.B1": strings.Repeat("Built and maintained deployment pipelines. ", 4)}}.NonNil()
	page, err := render.InterviewHTML(render.Interview{Header: sampleDocument(t), Language: "en", Content: first}, "")
	if err != nil || !strings.Contains(page, "<h2>Your stories</h2>") || !strings.Contains(page, `<span class="label">Answer with:</span> Pipelines`) ||
		!strings.Contains(page, `<p class="source">Source: DevOps Engineer at Verde Cloud: Built and maintained deployment pipelines. Built and maintained deployment pipel…</p>`) {
		t.Fatalf("a version 1 prep prints its stories: %v %s", err, page)
	}
	raw, err := render.InterviewDOCX(render.Interview{Header: sampleDocument(t), Language: "en", Content: first}, "")
	if document := docxPart(t, raw, "word/document.xml"); err != nil || !strings.Contains(document, ">Result: <") || !strings.Contains(document, "<w:i/>") {
		t.Fatalf("a version 1 prep DOCX: %v", err)
	}
}

func TestAVersionOnePrepShowsAsTheOtherRoundWithItsStories(t *testing.T) {
	story := "s1"
	prep := (&models.InterviewPrep{Written: &models.InterviewWritten{InterviewContent: models.InterviewContent{
		Questions: []models.InterviewQuestion{{ID: "q1", Kind: "role", Text: "Why?", Story: &story}, {ID: "q2", Kind: "gap", Text: "Terraform?"}},
		Stories:   []models.InterviewStory{{ID: "s1", Title: "Pipelines"}}}}}).Show()
	equal(t, prep.Questions[0].Source, "")
	equal(t, prep.Questions[0].Fit, "none")
	equal(t, prep.Questions[0].Answer, []string{})
	equal(t, prep.Questions[1].Fit, "none")
	equal(t, prep.Pitch, []string{})
	equal(t, len(prep.Stories), 1)
}

func interviewSource(t *testing.T) models.InterviewSource {
	t.Helper()
	cv := readyCv(t)
	return models.InterviewSource{Job: catalogJob(t, 0), Profile: richProfile(t), CV: &cv, Language: "en", Round: models.RoundFinal, Bank: sampleBank(t)}
}

func TestWriterWritesThePrepFromTheBankAndSaysWhyNot(t *testing.T) {
	store := &memoryAnalyses{kept: map[uuid.UUID]json.RawMessage{}}
	model := &fakeModel{replies: []modelReply{{output: analysisOutput}, {output: interviewOutput}}}
	source := interviewSource(t)
	at := time.Now()
	changed, edited, rewriting := source.Bank[1], source.Bank[2], source.Bank[0]
	changed.Sources = map[string]string{"E2.B2": "Set up backups every week."}
	edited.EditedAt, edited.Sources, edited.Situation = &at, map[string]string{"P1.B1": "A fact since removed."}, "My own words."
	rewriting.Status = models.StoryRewrite
	source.Bank = []models.Story{rewriting, changed, edited, source.Bank[0]}
	source.Refused = []string{"I keep a home lab that runs 12 containers."}
	prep := writer.New(model).KeepAnalyses(store).Interview(context.Background(), source)
	equal(t, prep.Status, models.InterviewReady)
	equal(t, prep.Model, "claude-sonnet-5-5")
	equal(t, prep.Round, models.RoundFinal)
	equal(t, prep.Rewrite, []uuid.UUID{changed.ID})
	equal(t, prep.Refused, 2)
	equal(t, prep.Written.Questions[5].Answer, []string{})
	equal(t, *prep.Written.Questions[0].Story, edited.ID.String())
	equal(t, model.last.Task, "interview")
	for _, want := range []string{`"round":"final"`, `"cv":{"name":"Andrei Popescu"`, `"situation":"My own words."`, `"refused":["I keep a home lab that runs 12 containers."]`} {
		if !strings.Contains(model.last.Prompt, want) {
			t.Fatalf("prompt lacks %s", want)
		}
	}
	if strings.Contains(model.last.Prompt, "Set up backups every week") {
		t.Fatal("a story whose facts changed is not offered")
	}

	source = interviewSource(t)
	source.CV.Tailoring.Close = []models.CloseSkill{{Skill: "Terraform", Via: []string{"Bash"}, Category: "Infrastructure as Code"}}
	again := &fakeModel{replies: []modelReply{{output: interviewOutput}}}
	if prep := writer.New(again).KeepAnalyses(store).Interview(context.Background(), source); prep.Status != models.InterviewReady ||
		!strings.Contains(again.last.Prompt, `"related":[{"skill":"Terraform","via":["Bash"]`) {
		t.Fatalf("the CV's close skills: %+v %s", prep, again.last.Prompt)
	}
	equal(t, again.calls, 1)

	equal(t, writer.New(nil).Interview(context.Background(), interviewSource(t)),
		models.InterviewPrep{JobID: source.Job.ID, Language: "en", Round: models.RoundFinal, Status: models.InterviewFailed, Reason: models.RulesOff})
	for _, tc := range []struct {
		replies []modelReply
		reason  string
	}{
		{[]modelReply{{err: claude.ErrNoToken}}, models.NoToken},
		{[]modelReply{{err: claude.ErrLoginNeeded}}, models.LoginNeeded},
		{[]modelReply{{output: analysisOutput}, {err: claude.ErrFailed}}, models.ClaudeFailed},
		{[]modelReply{{output: analysisOutput}, {output: json.RawMessage(`[]`)}, {output: json.RawMessage(`{"questions":[{"id":"q1","kind":"role","source":"ad","text":"Why?","why":{"text":"No reason.","facts":["E1"]}}]}`)}}, models.ClaudeFailed},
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
