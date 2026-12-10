package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	platformauth "forge.local/platform-auth-go"
	"github.com/google/uuid"

	"cv/internal/cvdoc"
	"cv/internal/data/repositories"
	"cv/internal/grounding"
	"cv/internal/identity"
	"cv/internal/models"
	"cv/internal/services"
	"cv/internal/upstream"
	"cv/internal/writer"
	"cv/tests/testutil"
)

func TestAFullQueueRefusesTheCvWithItsLimit(t *testing.T) {
	h, handler := newCvHarness(t)
	h.repo.fail = repositories.ErrQueueFull
	status, body := testutil.Do(t, handler, http.MethodPost, cvsPath, map[string]any{"job_id": jobID})
	envelope, _ := body["error"].(map[string]any)
	equal(t, status, http.StatusConflict)
	equal(t, envelope["code"], "CONSTRAINT_VIOLATION")
	equal(t, envelope["context"], map[string]any{"reason": "cv_queue_full", "limit": float64(repositories.MaxPending)})
	equal(t, h.queued, 0)
}

// factCatalogue checks sentences of language against one fact about the person and one about the job.
func factCatalogue(language, person, job string, known ...string) grounding.Catalogue {
	return grounding.Catalogue{Language: language, Known: known, Facts: map[string]grounding.Fact{
		"E1.B1": {ID: "E1.B1", Text: person, Owner: "E1"},
		"J2":    {ID: "J2", Text: job, Owner: "job"},
	}}
}

func TestNumbersAreComparedByValue(t *testing.T) {
	for _, tc := range []struct {
		language, fact, sentence string
		ok                       bool
	}{
		{"en", "Served 180,000 users", "Served 180,000 users.", true},
		{"en", "Served 180,000 users", "Served 180000 users.", true},
		{"en", "Served 180,000 users", "Served 180 000 users.", true},
		{"en", "Served 180 000 users", "Served 180,000 users.", true},
		{"ro", "Served 180 000 users", "A servit 180.000 de utilizatori.", true},
		{"ro", "Served 180,000 users", "A servit 180.000 de utilizatori.", true},
		{"ro", "Served 180,000 users", "A servit 180,000 de utilizatori.", true},
		{"ro", "Served 180.000 users", "A servit 180 000 de utilizatori.", true},
		{"en", "Handled 1500 tickets", "Handled 1,500 tickets.", true},
		{"en", "Handled 1500 tickets", "Handled 1.5k tickets.", true},
		{"ro", "Handled 1500 tickets", "A rezolvat 1.500 de tichete.", true},
		{"ro", "Handled 1500 tickets", "A rezolvat 1,5 mii de tichete.", true},
		{"en", "Handled 1,500 tickets", "Handled 1500 tickets.", true},
		{"en", "Cut costs by 1.5 times", "Cut costs 1.50 times.", true},
		{"ro", "Cut costs by 1.5 times", "A redus costurile de 1,5 ori.", true},
		{"en", "Reached 2 million users", "Reached 2,000,000 users.", true},
		{"en", "Reached 2 million users", "Reached 2M users.", true},
		{"ro", "Reached 2 million users", "A ajuns la 2 milioane de utilizatori.", true},
		{"en", "Kept 99.9% uptime", "Kept 99.9% uptime.", true},
		{"ro", "Kept 99.9% uptime", "Disponibilitate de 99,9%.", true},
		{"en", "Moved 1,234.5 TB", "Moved 1,234.5 TB.", true},
		{"ro", "Moved 1,234.5 TB", "A mutat 1.234,5 TB.", true},
		{"en", "Upgraded to Python 3.12.1", "Upgraded to Python 3.12.1.", true},
		{"en", "Built pipelines for 12 services", "Built pipelines for twelve services.", true},
		{"en", "Doubled release frequency", "Doubled how often the team released.", true},
		{"en", "Served 40,000 users", "Served thousands of users.", true},
		{"en", "Reached 2 million users", "Reached 2 million users across two regions.", false},
		{"ro", "Built pipelines for 5 teams", "A construit pipeline-uri pentru cinci echipe.", true},
		{"ro", "Built a new platform", "A construit o platformă nouă.", true},
		{"en", "Opt-in onboarding for every team", "Built opt-in onboarding.", true},
		{"en", "Reviewed every release", "Double-checked every release.", true},

		{"en", "Handled 15 tickets", "Handled 150 tickets.", false},
		{"en", "Handled 150 tickets", "Handled 15 tickets.", false},
		{"en", "Cut costs by 1.5 times", "Cut costs 15 times.", false},
		{"en", "Cut costs 15 times", "Cut costs 1.5 times.", false},
		{"en", "Handled 1500 tickets", "Handled 15k tickets.", false},
		{"en", "Handled 1500 tickets", "Handled 1.5 tickets.", false},
		{"en", "Handled 1,500 tickets", "Handled 1.5 tickets.", false},
		{"ro", "Handled 1,500 tickets", "A rezolvat 1,5 tichete.", false},
		{"en", "Reached 2 million users", "Reached 2 users.", false},
		{"en", "Reached 2 million users", "Reached 2k users.", false},
		{"en", "Kept 99.9% uptime", "Kept 9.99% uptime.", false},
		{"en", "Upgraded to Python 3.12.1", "Upgraded to Python 3.12.2.", false},
		{"en", "Served 180,000 users", "Served 18,000 users.", false},
		{"en", "Built internal services", "Built pipelines for twelve internal services.", false},
		{"en", "Automated releases", "Automated releases, cutting release time in half.", false},
		{"en", "Automated releases for five teams", "Automated releases for five teams, tripling release frequency.", false},
		{"en", "Automated releases", "Doubled deployment frequency.", false},
		{"en", "Served 400 users", "Served thousands of users.", false},
		{"ro", "Automated releases", "A înjumătățit timpul de livrare.", false},
		{"ro", "Built pipelines", "A construit pipeline-uri pentru cinci echipe.", false},
	} {
		c := factCatalogue(tc.language, tc.fact, "")
		got := c.Check(grounding.Sentence{Text: tc.sentence, Facts: []string{"E1.B1"}}, "E1")
		if (got == "") != tc.ok {
			t.Errorf("%s %q against %q: %q", tc.language, tc.sentence, tc.fact, got)
		}
	}
}

func TestALetterTakesThePersonsNumbersOnlyFromTheirOwnFacts(t *testing.T) {
	c := factCatalogue("en", "Built 3 deployment pipelines", "Serve 2 million users with 5 years of Python", "Python")
	for _, tc := range []struct {
		sentence grounding.Sentence
		want     string
	}{
		{grounding.Sentence{Text: "I bring 5 years of Python and built pipelines for 2 million users.", Facts: []string{"J2", "E1.B1"}},
			"names 5, which no cited fact holds"},
		{grounding.Sentence{Text: "Your platform serves 2 million users.", Facts: []string{"J2"}}, ""},
		{grounding.Sentence{Text: "I built 3 deployment pipelines.", Facts: []string{"J2", "E1.B1"}}, ""},
		{grounding.Sentence{Text: "I have served 2 million users.", Facts: []string{"J2"}}, "names 2 million, which no cited fact holds"},
		{grounding.Sentence{Text: "Am lucrat 5 ani cu Python.", Facts: []string{"J2"}}, "names 5, which no cited fact holds"},
	} {
		if got := c.CheckLetter(tc.sentence); got != tc.want {
			t.Errorf("%q: %q, want %q", tc.sentence.Text, got, tc.want)
		}
	}
}

func TestSkillsAreRecognisedUnderEveryName(t *testing.T) {
	c := factCatalogue("en", "Built services", "")
	c.Missing = []string{"Kubernetes", "PostgreSQL", "Golang", "JavaScript"}
	c.Related = []cvdoc.Related{{Skill: "Argo CD", Via: []string{"FluxCD"}, Category: "GitOps"}}
	c.Known = []string{"FluxCD"}
	for _, tc := range []struct{ text, want string }{
		{"Ran k8s clusters.", "claims Kubernetes, which the profile does not show"},
		{"Tuned Postgres queries.", "claims PostgreSQL, which the profile does not show"},
		{"Wrote Go services.", "claims Golang, which the profile does not show"},
		{"Built JS widgets.", "claims JavaScript, which the profile does not show"},
		{"Deployed with ArgoCD.", "names Argo CD, which the person knows only through FluxCD"},
		{"Helped the team go live in March.", ""},
		{"Go-live came early.", ""},
		{"Delivered with FluxCD.", ""},
	} {
		if got := c.Check(grounding.Sentence{Text: tc.text, Facts: []string{"E1.B1"}}, "E1"); got != tc.want {
			t.Errorf("%q: %q, want %q", tc.text, got, tc.want)
		}
	}
	equal(t, cvdoc.Names("Postgres"), []string{"Postgres", "PostgreSQL"})
	equal(t, cvdoc.Names("Rust"), []string{"Rust"})
}

func TestASentenceNamesOnlyToolsThePersonShows(t *testing.T) {
	c := factCatalogue("en", "Moved the builds from Jenkins to GitHub Actions", "Our stack runs on Kafka", "Python", "Docker", "EKS", "Postgres")
	c.Company, c.JobTitle = "Oracle", "Kafka Platform Engineer"
	for _, tc := range []struct {
		text  string
		facts []string
		want  string
	}{
		{"Automated deploys with CircleCI.", []string{"E1.B1"}, "names CircleCI, which the profile does not show"},
		{"Built a React front end.", []string{"E1.B1"}, "names React, which the profile does not show"},
		{"I bring Kafka to the team.", []string{"J2", "E1.B1"}, "names Kafka, which the profile does not show"},
		{"Ran Kubernetes on EKS.", []string{"E1.B1"}, ""},
		{"Tuned PostgreSQL queries in Python.", []string{"E1.B1"}, ""},
		{"Shipped every service in Docker.", []string{"E1.B1"}, ""},
		{"Moved the builds from Jenkins to GitHub Actions.", []string{"E1.B1"}, ""},
		{"React to alerts within minutes.", []string{"E1.B1"}, ""},
		{"Built dashboards that react to load.", []string{"E1.B1"}, ""},
		{"Your team runs Kafka.", []string{"J2"}, ""},
		{"I want to help Oracle grow.", []string{"J2"}, ""},
		{"I have done this myself: run Kafka every day.", []string{"J2"}, "names Kafka, which the profile does not show"},
		{"My years of Kafka are what you need.", []string{"J2"}, "names Kafka, which the profile does not show"},
		{"I applied for the Kafka Platform Engineer role at Oracle.", []string{"J2"}, ""},
	} {
		if got := c.CheckLetter(grounding.Sentence{Text: tc.text, Facts: tc.facts}); got != tc.want {
			t.Errorf("%q: %q, want %q", tc.text, got, tc.want)
		}
	}
	missing := cvdoc.ToolsNotShown([]string{"EKS", "k8s"})
	equal(t, contains(missing, "Kubernetes") || contains(missing, "EKS"), false)
	equal(t, contains(missing, "Jenkins"), true)
}

func contains(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}

func TestAKeptAnalysisIsFinalOnceVersioned(t *testing.T) {
	job := engineJob(t, 0)
	empty := json.RawMessage(`{"role":"r","priorities":[],"responsibilities":[],"requirements":[]}`)
	old, _ := grounding.ParseAnalysis(empty, job)
	equal(t, old.Final(), false)
	marked := grounding.Versioned(empty)
	equal(t, strings.Contains(string(marked), `"version":2`), true)
	kept, _ := grounding.ParseAnalysis(marked, job)
	equal(t, kept.Version, grounding.AnalysisVersion)
	equal(t, kept.Final(), true)
	withRequirements, _ := grounding.ParseAnalysis(analysisOutput, job)
	equal(t, withRequirements.Final(), true)
	equal(t, string(grounding.Versioned(json.RawMessage(`null`))), "null")
	equal(t, string(grounding.Versioned(json.RawMessage(`[1]`))), "[1]")
	prompt, _ := json.Marshal(kept)
	equal(t, strings.Contains(string(prompt), "version"), false)
}

func TestTheWriterReadsAJobOnceEvenWhenItAsksForNothing(t *testing.T) {
	job := catalogJob(t, 0)
	empty := json.RawMessage(`{"role":"r","priorities":[],"responsibilities":[],"requirements":[]}`)
	store := &memoryAnalyses{kept: map[uuid.UUID]json.RawMessage{}}
	model := &fakeModel{replies: []modelReply{{output: empty}}}
	w := writer.New(model).KeepAnalyses(store)
	for range 3 {
		if err := w.Analyze(context.Background(), job); err != nil {
			t.Fatal(err)
		}
	}
	equal(t, model.calls, 1)
	equal(t, strings.Contains(string(store.kept[job.ID]), `"version":2`), true)

	old := &memoryAnalyses{kept: map[uuid.UUID]json.RawMessage{job.ID: empty}}
	again := &fakeModel{replies: []modelReply{{output: analysisOutput}}}
	if err := writer.New(again).KeepAnalyses(old).Analyze(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	equal(t, again.calls, 1)
	equal(t, old.saved, 1)
}

func TestAKeptAnalysisReachesAJobStillOnTheRules(t *testing.T) {
	job := catalogJob(t, 0)
	store := &memoryAnalyses{kept: map[uuid.UUID]json.RawMessage{job.ID: grounding.Versioned(analysisOutput)}}
	jobs := &memoryRequirements{fail: errors.New("down")}
	model := &fakeModel{replies: []modelReply{{output: analysisOutput}}}
	w := writer.New(model).KeepAnalyses(store).KeepRequirements(jobs)
	job.RequirementsFrom = "rules"
	for range 2 {
		if err := w.Analyze(context.Background(), job); err != nil {
			t.Fatal(err)
		}
	}
	equal(t, jobs.sent, 2)
	jobs.fail = nil
	for range 2 {
		if err := w.Analyze(context.Background(), job); err != nil {
			t.Fatal(err)
		}
	}
	equal(t, jobs.sent, 3)
	equal(t, jobs.must, []string{"Terraform"})
	equal(t, model.calls, 0)

	job.RequirementsFrom = "analysis"
	fresh := &memoryRequirements{}
	if err := writer.New(model).KeepAnalyses(store).KeepRequirements(fresh).Analyze(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	equal(t, fresh.sent, 0)
}

// tenantMinter mints a token for the tenant the call is for.
type tenantMinter struct {
	mu      sync.Mutex
	tenants []string
}

func (m *tenantMinter) Token(_ context.Context, options platformauth.S2SRequestOptions) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tenants = append(m.tenants, options.TenantID)
	return "token-" + options.TenantID, nil
}

func TestABackgroundAnalysisWritesTheRequirementsForTheCaller(t *testing.T) {
	var (
		mu   sync.Mutex
		puts []string
	)
	jobsService := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		puts = append(puts, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
		mu.Unlock()
		_, _ = w.Write([]byte(`{}`))
	}))
	defer jobsService.Close()
	minter := &tenantMinter{}
	client := upstream.New(jobsService.URL, jobsService.URL).WithTokens(minter, minter)
	h := &cvHarness{repo: newMemoryCvs(), sources: newFakeSources(t), printer: &fakePrinter{}}
	model := &fakeModel{replies: []modelReply{{output: analysisOutput}}}
	service := services.NewCvService(h.repo, h.sources, h.printer, func() {}).
		WithProbes(&memoryProbes{kept: map[string]repositories.StoredProbe{}}, writer.New(model).KeepRequirements(client))
	settled := make(chan struct{}, 1)
	service.OnProbeSettled(func() { settled <- struct{}{} })
	caller := identity.New(uuid.New(), "ana")
	probe, err := service.Analyze(context.Background(), caller, catalogJob(t, 0).ID)
	if err != nil || probe.Status != models.ProbePending {
		t.Fatalf("analysis: %+v %v", probe, err)
	}
	select {
	case <-settled:
	case <-time.After(5 * time.Second):
		t.Fatal("the analysis never finished")
	}
	mu.Lock()
	defer mu.Unlock()
	equal(t, puts, []string{"PUT /api/v1/jobs/" + jobID + "/requirements Bearer token-" + caller.TenantID.String()})
}

// identityProber records the identity each background call runs for.
type identityProber struct {
	*fakeProber
	seen chan identity.IdentityContext
}

func (p identityProber) Questions(ctx context.Context, job models.Job, profile models.Profile) ([]models.ProbeQuestion, error) {
	ident, _ := identity.FromContext(ctx)
	p.seen <- ident
	return p.fakeProber.Questions(ctx, job, profile)
}

func TestBackgroundQuestionsRunForTheCaller(t *testing.T) {
	h := &cvHarness{repo: newMemoryCvs(), sources: newFakeSources(t), printer: &fakePrinter{}}
	prober := identityProber{fakeProber: &fakeProber{available: true}, seen: make(chan identity.IdentityContext, 1)}
	service := services.NewCvService(h.repo, h.sources, h.printer, func() {}).WithProbes(&memoryProbes{kept: map[string]repositories.StoredProbe{}}, prober)
	caller := identity.New(uuid.New(), "ana")
	if _, err := service.Probe(context.Background(), caller, catalogJob(t, 0).ID); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-prober.seen:
		equal(t, got.TenantID, caller.TenantID)
	case <-time.After(5 * time.Second):
		t.Fatal("the questions were never asked")
	}
}

// identityLetterWriter records the identity a letter is written for.
type identityLetterWriter struct{ seen chan identity.IdentityContext }

func (w identityLetterWriter) Letter(ctx context.Context, _ *repositories.Task, _ models.Cv, recruiter string) models.Letter {
	ident, _ := identity.FromContext(ctx)
	w.seen <- ident
	return models.Letter{Status: models.LetterReady, Recruiter: recruiter, Texts: &models.LetterTexts{CoverLetter: "Dear team,"}}
}

func TestABackgroundLetterRunsForTheCaller(t *testing.T) {
	h := &cvHarness{repo: newMemoryCvs(), sources: newFakeSources(t), printer: &fakePrinter{}}
	letters := &memoryLetters{kept: map[uuid.UUID]models.Letter{}, cvs: h.repo, profile: sampleProfile(t)}
	author := identityLetterWriter{seen: make(chan identity.IdentityContext, 1)}
	service := services.NewCvService(h.repo, h.sources, h.printer, func() {}).WithLetters(letters, author)
	caller := identity.New(uuid.New(), "ana")
	cv, err := service.Create(context.Background(), caller, models.CvRequest{JobID: jobID})
	if err != nil {
		t.Fatal(err)
	}
	h.repo.ready(t, cv.ID.String())
	if _, err := service.WriteLetter(context.Background(), caller, cv.ID, models.LetterRequest{}); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-author.seen:
		equal(t, got.TenantID, caller.TenantID)
	case <-time.After(5 * time.Second):
		t.Fatal("the letter was never written")
	}
}
