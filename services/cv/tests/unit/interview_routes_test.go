package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"cv/internal/apperrors"
	"cv/internal/cvdoc"
	"cv/internal/grounding"
	"cv/internal/identity"
	"cv/internal/models"
	"cv/internal/routes"
	"cv/internal/services"
	"cv/internal/writer"
	"cv/tests/testutil"
)

// memoryInterviews keeps interview preps in memory, one per job, language and round.
type memoryInterviews struct {
	mu   sync.Mutex
	kept map[uuid.UUID]*models.InterviewPrep
	fail error
}

func (m *memoryInterviews) find(match func(*models.InterviewPrep) bool) *models.InterviewPrep {
	for _, prep := range m.kept {
		if match(prep) {
			copied := *prep
			return &copied
		}
	}
	return nil
}

func (m *memoryInterviews) Interview(_ context.Context, _ identity.IdentityContext, jobID uuid.UUID, language, round string) (*models.InterviewPrep, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.find(func(p *models.InterviewPrep) bool {
		return p.JobID == jobID && p.Language == language && p.Round == round
	}), m.fail
}

func (m *memoryInterviews) InterviewByID(_ context.Context, _ identity.IdentityContext, id uuid.UUID) (*models.InterviewPrep, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.find(func(p *models.InterviewPrep) bool { return *p.ID == id }), m.fail
}

func (m *memoryInterviews) StartInterview(_ context.Context, _ identity.IdentityContext, jobID uuid.UUID, language, round string) (*models.InterviewPrep, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	id, at := uuid.New(), time.Now()
	if found := m.find(func(p *models.InterviewPrep) bool {
		return p.JobID == jobID && p.Language == language && p.Round == round
	}); found != nil {
		id = *found.ID
	}
	prep := &models.InterviewPrep{ID: &id, JobID: jobID, Language: language, Round: round, Status: models.InterviewWriting, UpdatedAt: &at}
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
	if m.fail != nil {
		return nil, m.fail
	}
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

// memoryStories keeps the story bank and the refused claims of one person in memory.
type memoryStories struct {
	mu      sync.Mutex
	banks   map[string]*models.StoryBank
	claims  []models.RefusedClaim
	fail    error
	rewrote []uuid.UUID
}

func newMemoryStories() *memoryStories { return &memoryStories{banks: map[string]*models.StoryBank{}} }

func (m *memoryStories) StoryBank(_ context.Context, _ identity.IdentityContext, language string) (*models.StoryBank, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	bank, ok := m.banks[language]
	if !ok || m.fail != nil {
		return nil, m.fail
	}
	copied := *bank
	copied.Stories = slices.Clone(bank.Stories)
	return &copied, nil
}

func (m *memoryStories) StartStoryBank(ctx context.Context, ident identity.IdentityContext, language string) (*models.StoryBank, error) {
	m.mu.Lock()
	if m.fail != nil {
		m.mu.Unlock()
		return nil, m.fail
	}
	bank, ok := m.banks[language]
	if !ok {
		bank = &models.StoryBank{Language: language, Stories: []models.Story{}}
		m.banks[language] = bank
	}
	at := time.Now()
	bank.Status, bank.Reason, bank.LimitUntil, bank.UpdatedAt = models.InterviewWriting, "", nil, &at
	m.mu.Unlock()
	return m.StoryBank(ctx, ident, language)
}

func (m *memoryStories) FinishStoryBank(_ context.Context, _ identity.IdentityContext, written models.StoryBank) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	bank := m.banks[written.Language]
	if bank.Status != models.InterviewWriting {
		return nil
	}
	bank.Status, bank.Reason, bank.LimitUntil = written.Status, written.Reason, written.LimitUntil
	if written.Status != models.InterviewReady {
		return nil
	}
	kept := []models.Story{}
	for _, story := range bank.Stories {
		if story.EditedAt != nil {
			kept = append(kept, story)
		}
	}
	for _, story := range written.Stories {
		story.ID = uuid.New()
		kept = append(kept, story.NonNil())
	}
	bank.Stories = kept
	return nil
}

func (m *memoryStories) story(id uuid.UUID) (*models.StoryBank, int) {
	for _, bank := range m.banks {
		if at := slices.IndexFunc(bank.Stories, func(story models.Story) bool { return story.ID == id }); at >= 0 {
			return bank, at
		}
	}
	return nil, -1
}

func (m *memoryStories) EditStory(_ context.Context, _ identity.IdentityContext, id uuid.UUID, edit models.StoryEdit) (*models.Story, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	bank, at := m.story(id)
	if bank == nil {
		return nil, m.fail
	}
	story := &bank.Stories[at]
	edited := time.Now()
	story.Title, story.Situation, story.Task, story.Action, story.Result, story.Reflection = edit.Title, edit.Situation, edit.Task, edit.Action, edit.Result, edit.Reflection
	story.Status, story.EditedAt = models.StoryOK, &edited
	copied := *story
	return &copied, nil
}

func (m *memoryStories) DeleteStory(_ context.Context, _ identity.IdentityContext, id uuid.UUID) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	bank, at := m.story(id)
	if bank == nil {
		return false, m.fail
	}
	bank.Stories = slices.Delete(bank.Stories, at, at+1)
	return true, nil
}

func (m *memoryStories) RewriteStories(_ context.Context, _ identity.IdentityContext, ids []uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rewrote = append(m.rewrote, ids...)
	for _, id := range ids {
		if bank, at := m.story(id); bank != nil {
			bank.Stories[at].Status = models.StoryRewrite
		}
	}
	return nil
}

func (m *memoryStories) RefusedClaims(context.Context, identity.IdentityContext) ([]models.RefusedClaim, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.claims), m.fail
}

func (m *memoryStories) RefuseClaim(_ context.Context, _ identity.IdentityContext, text string) (*models.RefusedClaim, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	for _, claim := range m.claims {
		if strings.EqualFold(claim.Text, text) {
			return &claim, nil
		}
	}
	claim := models.RefusedClaim{ID: uuid.New(), Text: text, CreatedAt: time.Now()}
	m.claims = append(m.claims, claim)
	return &claim, nil
}

func (m *memoryStories) DeleteRefusedClaim(_ context.Context, _ identity.IdentityContext, id uuid.UUID) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	at := slices.IndexFunc(m.claims, func(claim models.RefusedClaim) bool { return claim.ID == id })
	if at < 0 {
		return false, m.fail
	}
	m.claims = slices.Delete(m.claims, at, at+1)
	return true, nil
}

// fakeInterviewWriter writes the recorded bank and prep once released, in the language asked for.
type fakeInterviewWriter struct {
	t       *testing.T
	mu      sync.Mutex
	release chan struct{}
	state   models.WriterStatus
	sources []models.InterviewSource
	banks   []models.StorySource
	rewrite bool
}

func (f *fakeInterviewWriter) Status() models.WriterStatus { return f.state }

func (f *fakeInterviewWriter) gate() {
	f.mu.Lock()
	release := f.release
	f.mu.Unlock()
	<-release
}

func (f *fakeInterviewWriter) Interview(_ context.Context, source models.InterviewSource) models.InterviewPrep {
	f.gate()
	f.mu.Lock()
	f.sources = append(f.sources, source)
	f.mu.Unlock()
	c := interviewCatalogue(f.t, source.Language).WithRefused(source.Refused)
	content, _ := c.AssembleInterview(recordedInterview(f.t), grounding.Prep{Round: source.Round, Bank: source.Bank})
	prep := models.InterviewPrep{Status: models.InterviewReady, Model: "claude-sonnet-5-5", Refused: 1, Written: &models.InterviewWritten{InterviewContent: content}}
	if f.rewrite && len(source.Bank) > 0 {
		prep.Rewrite = []uuid.UUID{source.Bank[0].ID}
	}
	return prep
}

func (f *fakeInterviewWriter) Stories(_ context.Context, source models.StorySource) models.StoryBank {
	f.gate()
	f.mu.Lock()
	f.banks = append(f.banks, source)
	f.mu.Unlock()
	stories, _ := grounding.Build(source.Profile, cvdoc.Job{}, request(), now).AssembleStories(recordedStories(f.t), grounding.MaxBankStories)
	return models.StoryBank{Language: source.Language, Status: models.InterviewReady, Stories: stories}
}

type interviewKit struct {
	h       *cvHarness
	preps   *memoryInterviews
	stories *memoryStories
	author  *fakeInterviewWriter
	handler http.Handler
}

func interviewHarness(t *testing.T) interviewKit {
	t.Helper()
	h := &cvHarness{repo: newMemoryCvs(), sources: newFakeSources(t), printer: &fakePrinter{}}
	preps := &memoryInterviews{kept: map[uuid.UUID]*models.InterviewPrep{}}
	stories := newMemoryStories()
	author := &fakeInterviewWriter{t: t, release: make(chan struct{}), state: models.WriterStatus{State: "ok"}}
	service := services.NewCvService(h.repo, h.sources, h.printer, func() {}).WithInterviews(preps, author).WithStories(stories, stories)
	router := chi.NewRouter()
	routes.Register(router, routes.Deps{DB: okPinger{}, Cvs: service, Writer: writer.New(nil)})
	dev := identity.Dev()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		router.ServeHTTP(w, r.WithContext(identity.WithContext(r.Context(), dev)))
	})
	return interviewKit{h: h, preps: preps, stories: stories, author: author, handler: handler}
}

// settled polls path until its status is no longer writing.
func settled(t *testing.T, handler http.Handler, path string) map[string]any {
	t.Helper()
	for range 2000 {
		if _, body := testutil.Do(t, handler, http.MethodGet, path, nil); body["status"] != "writing" {
			return body
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("%s is still writing", path)
	return nil
}

// bankWriting waits for the prep's goroutine to mark the story bank writing.
func bankWriting(t *testing.T, handler http.Handler) {
	t.Helper()
	var bank map[string]any
	for range 2000 {
		if _, bank = testutil.Do(t, handler, http.MethodGet, "/api/v1/stories", nil); bank["status"] == "writing" {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("the bank is written first: %v", bank)
}

func TestInterviewPrepRoundsThroughRoutes(t *testing.T) {
	kit := interviewHarness(t)
	handler := kit.handler
	path := "/api/v1/jobs/" + jobID + "/interview-prep"
	status, none := testutil.Do(t, handler, http.MethodGet, path, nil)
	if status != http.StatusOK || none["status"] != "none" || none["id"] != nil || none["language"] != "en" || none["round"] != "other" ||
		none["job_id"] != jobID || len(none["questions"].([]any)) != 0 || len(none["pitch"].([]any)) != 0 || none["edited_at"] != nil {
		t.Fatalf("none yet: %d %v", status, none)
	}
	if _, hr := testutil.Do(t, handler, http.MethodGet, path+"?round=hr", nil); hr["round"] != "hr" {
		t.Fatalf("round: %v", hr)
	}
	for _, tc := range []struct {
		method, path string
		body         any
		field        string
	}{
		{http.MethodGet, path + "?language=de", nil, "language"},
		{http.MethodGet, path + "?round=panel", nil, "round"},
		{http.MethodPost, path, map[string]any{"language": "fr"}, "language"},
		{http.MethodPost, path, map[string]any{"round": "screen"}, "round"},
		{http.MethodPost, "/api/v1/jobs/nope/interview-prep", nil, "job_id"},
	} {
		if status, body := testutil.Do(t, handler, tc.method, tc.path, tc.body); status != http.StatusUnprocessableEntity || errorField(body) != tc.field {
			t.Fatalf("%s %s: %d %v", tc.method, tc.path, status, body)
		}
	}
	if status, _ := testutil.Do(t, handler, http.MethodPost, path, "{"); status != http.StatusUnprocessableEntity {
		t.Fatalf("bad JSON: %d", status)
	}

	_, cv := testutil.Do(t, handler, http.MethodPost, cvsPath, map[string]any{"job_id": jobID})
	kit.h.repo.ready(t, cv["id"].(string))
	var technical string
	for range 2 {
		status, body := testutil.Do(t, handler, http.MethodPost, path, map[string]any{"language": "en", "round": "technical"})
		if status != http.StatusAccepted || body["status"] != "writing" || body["round"] != "technical" || (technical != "" && body["id"] != technical) {
			t.Fatalf("writing: %d %v", status, body)
		}
		technical = body["id"].(string)
	}
	bankWriting(t, handler)
	if status, again := testutil.Do(t, handler, http.MethodPost, "/api/v1/stories", map[string]any{"language": "en"}); status != http.StatusAccepted ||
		again["status"] != "writing" {
		t.Fatalf("the bank already being written: %d %v", status, again)
	}
	close(kit.author.release)
	ready := settled(t, handler, path+"?round=technical")
	equal(t, len(kit.author.banks), 1)
	equal(t, kit.author.sources[0].Round, "technical")
	equal(t, len(kit.author.sources[0].Bank), 2)
	equal(t, kit.author.sources[0].CV.ID.String(), cv["id"])
	if ready["status"] != "ready" || ready["id"] != technical || ready["round"] != "technical" || len(ready["questions"].([]any)) != 6 ||
		len(ready["pitch"].([]any)) != 0 || len(ready["stories"].([]any)) != 0 || ready["sources"].(map[string]any)["J8"] == nil {
		t.Fatalf("ready: %v", ready)
	}
	first := ready["questions"].([]any)[0].(map[string]any)
	if first["source"] != "ad" || first["fit"] != "strong" || first["story"] == nil || len(first["answer"].([]any)) != 1 {
		t.Fatalf("a question with its answer and story: %v", first)
	}
	if last := ready["questions"].([]any)[5].(map[string]any); last["story"] != nil || last["fit"] != "none" || last["source"] != "round" {
		t.Fatalf("a story of a project the profile does not hold: %v", last)
	}
	status, bank := testutil.Do(t, handler, http.MethodGet, "/api/v1/stories?language=en", nil)
	if status != http.StatusOK || bank["status"] != "ready" || len(bank["stories"].([]any)) != 2 {
		t.Fatalf("bank: %d %v", status, bank)
	}
	story := bank["stories"].([]any)[0].(map[string]any)
	if story["id"] == nil || story["reflection"] == "" || story["status"] != "ok" || story["edited_at"] != nil || len(story["topics"].([]any)) != 2 ||
		story["from"] != "DevOps Engineer at Verde Cloud" {
		t.Fatalf("story: %v", story)
	}
	if first["story"] != story["id"] {
		t.Fatalf("a question points to the bank's story: %v %v", first["story"], story["id"])
	}

	kit.author.mu.Lock()
	kit.author.release = make(chan struct{})
	kit.author.mu.Unlock()
	status, hr := testutil.Do(t, handler, http.MethodPost, path, map[string]any{"language": "en", "round": "hr"})
	if status != http.StatusAccepted || hr["id"] == technical {
		t.Fatalf("one prep per round: %d %v", status, hr)
	}
	close(kit.author.release)
	hr = settled(t, handler, path+"?round=hr")
	equal(t, len(kit.author.banks), 1)
	if len(hr["pitch"].([]any)) != 3 {
		t.Fatalf("an hr prep has the pitch: %v", hr)
	}

	edit := "/api/v1/interview-prep/" + hr["id"].(string)
	long := strings.Repeat("a", grounding.MaxEditedSentence+1)
	for _, tc := range []struct {
		path  string
		body  map[string]any
		field string
	}{
		{edit, map[string]any{"questions": []map[string]any{{"id": "q1", "text": "Why?", "answer": []string{"1", "2", "3", "4", "5", "6", "7", "8", "9"}}}}, "questions"},
		{edit, map[string]any{"questions": []map[string]any{{"id": "q1", "text": "Why?", "answer": []string{long}}}}, "questions"},
		{edit, map[string]any{"pitch": []string{"1", "2", "3", "4", "5", "6"}}, "pitch"},
		{edit, map[string]any{"pitch": []string{long}}, "pitch"},
		{"/api/v1/interview-prep/" + technical, map[string]any{"pitch": []string{"Mine."}}, "pitch"},
		{edit, map[string]any{"questions": []map[string]any{{"id": "q9", "text": "Why?"}}}, "questions"},
	} {
		if status, body := testutil.Do(t, handler, http.MethodPut, tc.path, tc.body); status != http.StatusUnprocessableEntity || errorField(body) != tc.field {
			t.Fatalf("%v: %d %v", tc.body, status, body)
		}
	}
	status, edited := testutil.Do(t, handler, http.MethodPut, edit, map[string]any{
		"questions": []map[string]any{{"id": "q1", "text": "First?", "why": "Mine.", "answer": []string{" My answer. ", " "}}, {"id": "q3", "text": "Third?"}},
		"ask":       []string{"Mine?"}, "pitch": []string{" I am me. ", "I build things."},
	})
	questions, _ := edited["questions"].([]any)
	if status != http.StatusOK || edited["edited_at"] == nil || len(questions) != 2 || edited["pitch"].([]any)[0] != "I am me." {
		t.Fatalf("edited: %d %v", status, edited)
	}
	if one, three := questions[0].(map[string]any), questions[1].(map[string]any); len(one["answer"].([]any)) != 1 || one["answer"].([]any)[0] != "My answer." ||
		len(three["answer"].([]any)) != 2 || three["story"] == nil || three["fit"] != "strong" {
		t.Fatalf("answers edited and kept, stories kept: %v", questions)
	}
	if status, kept := testutil.Do(t, handler, http.MethodPut, edit, map[string]any{"questions": []map[string]any{{"id": "q1", "text": "First?"}}}); status != http.StatusOK ||
		len(kept["pitch"].([]any)) != 2 {
		t.Fatalf("a pitch left out of the edit is kept: %d %v", status, kept)
	}

	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, edit+"/file?format=pdf", nil))
	if res.Code != http.StatusOK || res.Header().Get("Content-Disposition") != "attachment; filename=Andrei_Popescu_Interview_Capgemini_Romania.pdf" ||
		!strings.Contains(kit.h.printer.page, "I am me.") || !strings.Contains(kit.h.printer.page, "Answer with:</span> Deployment pipelines for internal services") {
		t.Fatalf("file: %d %v", res.Code, res.Header())
	}

	parsed := uuid.MustParse(technical)
	kit.preps.mu.Lock()
	old := time.Now().Add(-time.Hour)
	kit.preps.kept[parsed].Status, kit.preps.kept[parsed].UpdatedAt = models.InterviewWriting, &old
	kit.preps.mu.Unlock()
	if _, body := testutil.Do(t, handler, http.MethodGet, path+"?round=technical", nil); body["status"] != "failed" || body["reason"] != "claude_failed" {
		t.Fatalf("left writing by a stopped service: %v", body)
	}
	kit.preps.mu.Lock()
	kit.preps.kept[parsed].Status = models.InterviewReady
	kit.preps.mu.Unlock()

	kit.author.mu.Lock()
	kit.author.release, kit.author.rewrite = make(chan struct{}), true
	kit.author.mu.Unlock()
	close(kit.author.release)
	testutil.Do(t, handler, http.MethodPost, path, map[string]any{"round": "manager"})
	settled(t, handler, path+"?round=manager")
	equal(t, len(kit.stories.rewrote), 1)
	if _, bank := testutil.Do(t, handler, http.MethodGet, "/api/v1/stories", nil); bank["stories"].([]any)[0].(map[string]any)["status"] != "rewrite" {
		t.Fatalf("a story whose facts changed is marked: %v", bank)
	}

	kit.stories.mu.Lock()
	kit.stories.fail = errors.New("down")
	kit.stories.mu.Unlock()
	testutil.Do(t, handler, http.MethodPost, path, map[string]any{"round": "final"})
	if failed := settled(t, handler, path+"?round=final"); failed["status"] != "failed" || failed["reason"] != "claude_failed" {
		t.Fatalf("a bank that cannot be read fails the prep: %v", failed)
	}
	kit.stories.mu.Lock()
	kit.stories.fail = nil
	kit.stories.mu.Unlock()
}

func TestAVersionOnePrepKeepsItsStoriesThroughAnEdit(t *testing.T) {
	kit := interviewHarness(t)
	id, at := uuid.New(), time.Now()
	story := "s1"
	kit.preps.kept[id] = &models.InterviewPrep{ID: &id, JobID: uuid.MustParse(jobID), Language: "en", Round: models.RoundOther, Status: models.InterviewReady,
		UpdatedAt: &at, Written: &models.InterviewWritten{InterviewContent: models.InterviewContent{
			Questions: []models.InterviewQuestion{{ID: "q1", Kind: "role", Text: "Why?", Story: &story}, {ID: "q2", Kind: "gap", Text: "Terraform?"}},
			Stories:   []models.InterviewStory{{ID: "s1", Title: "Pipelines", Situation: "S", Task: "T", Action: "A", Result: "R"}}}}}
	path := "/api/v1/jobs/" + jobID + "/interview-prep"
	_, prep := testutil.Do(t, kit.handler, http.MethodGet, path, nil)
	first := prep["questions"].([]any)[0].(map[string]any)
	if _, sourced := first["source"]; prep["round"] != "other" || len(prep["stories"].([]any)) != 1 || first["fit"] != "none" || sourced {
		t.Fatalf("a version 1 prep: %v", prep)
	}
	edit := "/api/v1/interview-prep/" + id.String()
	for _, tc := range []struct {
		body  map[string]any
		field string
	}{
		{map[string]any{"ask": []string{strings.Repeat("a", 301)}}, "ask"},
		{map[string]any{"ask": []string{"1", "2", "3", "4", "5", "6", "7"}}, "ask"},
		{map[string]any{"questions": make([]map[string]any, 13)}, "questions"},
		{map[string]any{"questions": []map[string]any{{"id": "q1", "text": "  "}}}, "questions"},
		{map[string]any{"questions": []map[string]any{{"id": "q1", "text": "Why?", "why": strings.Repeat("a", 501)}}}, "questions"},
		{map[string]any{"questions": []map[string]any{{"id": "q1", "text": "Why?"}, {"id": "q1", "text": "Again?"}}}, "questions"},
	} {
		if status, body := testutil.Do(t, kit.handler, http.MethodPut, edit, tc.body); status != http.StatusUnprocessableEntity || errorField(body) != tc.field {
			t.Fatalf("%v: %d %v", tc.body, status, body)
		}
	}
	status, kept := testutil.Do(t, kit.handler, http.MethodPut, edit, map[string]any{"questions": []map[string]any{{"id": "q1", "text": "Mine?"}},
		"stories": []any{}, "ask": []string{" Mine? ", " "}})
	if status != http.StatusOK || len(kept["stories"].([]any)) != 1 || kept["questions"].([]any)[0].(map[string]any)["story"] != "s1" ||
		kept["ask"].([]any)[0] != "Mine?" || len(kept["ask"].([]any)) != 1 {
		t.Fatalf("a version 1 prep's stories stay as written: %d %v", status, kept)
	}
}

func TestTheStoryBankThroughRoutes(t *testing.T) {
	kit := interviewHarness(t)
	handler := kit.handler
	if status, none := testutil.Do(t, handler, http.MethodGet, "/api/v1/stories?language=ro", nil); status != http.StatusOK || none["status"] != "none" ||
		none["language"] != "ro" || len(none["stories"].([]any)) != 0 {
		t.Fatalf("none: %d %v", status, none)
	}
	for _, tc := range []struct {
		method, path string
		body         any
		field        string
	}{
		{http.MethodGet, "/api/v1/stories?language=de", nil, "language"},
		{http.MethodPost, "/api/v1/stories", map[string]any{"language": "de"}, "language"},
		{http.MethodPut, "/api/v1/stories/nope", map[string]any{}, "id"},
		{http.MethodDelete, "/api/v1/stories/nope", nil, "id"},
	} {
		if status, body := testutil.Do(t, handler, tc.method, tc.path, tc.body); status != http.StatusUnprocessableEntity || errorField(body) != tc.field {
			t.Fatalf("%s %s: %d %v", tc.method, tc.path, status, body)
		}
	}
	for _, path := range []string{"/api/v1/stories", "/api/v1/stories/" + uuid.NewString()} {
		if status, _ := testutil.Do(t, handler, http.MethodPost, path, "{"); status != http.StatusUnprocessableEntity && status != http.StatusMethodNotAllowed {
			t.Fatalf("bad JSON: %d", status)
		}
	}
	status, writing := testutil.Do(t, handler, http.MethodPost, "/api/v1/stories", nil)
	if status != http.StatusAccepted || writing["status"] != "writing" || writing["language"] != "en" {
		t.Fatalf("writing: %d %v", status, writing)
	}
	close(kit.author.release)
	bank := settled(t, handler, "/api/v1/stories")
	stories := bank["stories"].([]any)
	if bank["status"] != "ready" || len(stories) != 2 {
		t.Fatalf("ready: %v", bank)
	}
	first := "/api/v1/stories/" + stories[0].(map[string]any)["id"].(string)
	for _, body := range []map[string]any{
		{"title": " ", "situation": "S", "task": "T", "action": "A", "result": "R"},
		{"title": "T", "situation": "", "task": "T", "action": "A", "result": "R"},
		{"title": strings.Repeat("t", 121), "situation": "S", "task": "T", "action": "A", "result": "R"},
		{"title": "T", "situation": "S", "task": "T", "action": "A", "result": "R", "reflection": strings.Repeat("r", 1001)},
	} {
		if status, answer := testutil.Do(t, handler, http.MethodPut, first, body); status != http.StatusUnprocessableEntity || errorField(answer) != "story" {
			t.Fatalf("%v: %d %v", body, status, answer)
		}
	}
	if status, _ := testutil.Do(t, handler, http.MethodPut, first, "{"); status != http.StatusUnprocessableEntity {
		t.Fatalf("bad JSON: %d", status)
	}
	status, edited := testutil.Do(t, handler, http.MethodPut, first, map[string]any{"title": " Mine ", "situation": "S", "task": "T", "action": "A", "result": "R",
		"reflection": "What I took from it."})
	if status != http.StatusOK || edited["title"] != "Mine" || edited["edited_at"] == nil || edited["status"] != "ok" || edited["reflection"] != "What I took from it." {
		t.Fatalf("edited: %d %v", status, edited)
	}
	unknown := "/api/v1/stories/" + uuid.NewString()
	if status, _ := testutil.Do(t, handler, http.MethodPut, unknown, map[string]any{"title": "T", "situation": "S", "task": "T", "action": "A", "result": "R"}); status != http.StatusNotFound {
		t.Fatalf("unknown story: %d", status)
	}
	if status, _ := testutil.Do(t, handler, http.MethodDelete, "/api/v1/stories/"+stories[1].(map[string]any)["id"].(string), nil); status != http.StatusNoContent {
		t.Fatalf("delete: %d", status)
	}
	if status, _ := testutil.Do(t, handler, http.MethodDelete, unknown, nil); status != http.StatusNotFound {
		t.Fatalf("delete unknown: %d", status)
	}

	kit.author.mu.Lock()
	kit.author.release = make(chan struct{})
	kit.author.mu.Unlock()
	testutil.Do(t, handler, http.MethodPost, "/api/v1/refused-claims", map[string]any{"text": "I led a team."})
	status, again := testutil.Do(t, handler, http.MethodPost, "/api/v1/stories", map[string]any{"language": "en"})
	if status != http.StatusAccepted || again["status"] != "writing" || len(again["stories"].([]any)) != 1 {
		t.Fatalf("writing again: %d %v", status, again)
	}
	close(kit.author.release)
	bank = settled(t, handler, "/api/v1/stories")
	equal(t, len(kit.author.banks[1].Kept), 1)
	equal(t, kit.author.banks[1].Refused, []string{"I led a team."})
	if titles := bank["stories"].([]any); len(titles) != 3 || titles[0].(map[string]any)["title"] != "Mine" {
		t.Fatalf("the edited story is kept, the others replaced: %v", bank)
	}

	kit.stories.mu.Lock()
	old := time.Now().Add(-time.Hour)
	kit.stories.banks["en"].Status, kit.stories.banks["en"].UpdatedAt = models.InterviewWriting, &old
	kit.stories.mu.Unlock()
	if _, body := testutil.Do(t, handler, http.MethodGet, "/api/v1/stories", nil); body["status"] != "failed" || body["reason"] != "claude_failed" {
		t.Fatalf("left writing by a stopped service: %v", body)
	}
	kit.stories.mu.Lock()
	kit.stories.fail = errors.New("down")
	kit.stories.mu.Unlock()
	for _, tc := range []struct{ method, path string }{{http.MethodGet, "/api/v1/stories"}, {http.MethodPost, "/api/v1/stories?language=ro"},
		{http.MethodDelete, unknown}} {
		if status, _ := testutil.Do(t, handler, tc.method, tc.path, map[string]any{"language": "ro"}); status < http.StatusInternalServerError {
			t.Fatalf("%s %s: a store failure fails: %d", tc.method, tc.path, status)
		}
	}
	if status, _ := testutil.Do(t, handler, http.MethodPut, unknown, map[string]any{"title": "T", "situation": "S", "task": "T", "action": "A", "result": "R"}); status < http.StatusInternalServerError {
		t.Fatalf("an edit on a failing store: %d", status)
	}
}

func TestRefusedClaimsThroughRoutes(t *testing.T) {
	kit := interviewHarness(t)
	handler := kit.handler
	if status, list := doList(t, handler, http.MethodGet, "/api/v1/refused-claims"); status != http.StatusOK || len(list) != 0 {
		t.Fatalf("none: %d %v", status, list)
	}
	path := "/api/v1/jobs/" + jobID + "/interview-prep"
	status, writing := testutil.Do(t, handler, http.MethodPost, path, map[string]any{"round": "hr"})
	if status != http.StatusAccepted {
		t.Fatalf("writing: %d %v", status, writing)
	}
	for _, tc := range []struct {
		body   map[string]any
		status int
	}{
		{map[string]any{"text": " ... "}, http.StatusUnprocessableEntity},
		{map[string]any{"text": strings.Repeat("a", services.MaxClaim+1)}, http.StatusUnprocessableEntity},
		{map[string]any{"text": "Fine.", "interview_prep_id": uuid.NewString()}, http.StatusNotFound},
		{map[string]any{"text": "Fine.", "interview_prep_id": writing["id"]}, http.StatusConflict},
	} {
		if status, body := testutil.Do(t, handler, http.MethodPost, "/api/v1/refused-claims", tc.body); status != tc.status {
			t.Fatalf("%v: %d %v", tc.body, status, body)
		}
	}
	if status, _ := testutil.Do(t, handler, http.MethodPost, "/api/v1/refused-claims", "{"); status != http.StatusUnprocessableEntity {
		t.Fatalf("bad JSON: %d", status)
	}
	close(kit.author.release)
	prep := settled(t, handler, path+"?round=hr")
	answer := prep["questions"].([]any)[2].(map[string]any)["answer"].([]any)[1].(string)
	pitch := prep["pitch"].([]any)[1].(string)

	status, claim := testutil.Do(t, handler, http.MethodPost, "/api/v1/refused-claims", map[string]any{"text": "  " + strings.ToUpper(answer) + " ", "interview_prep_id": prep["id"]})
	if status != http.StatusCreated || claim["id"] == nil || claim["text"] != strings.ToUpper(answer) || claim["created_at"] == nil {
		t.Fatalf("refused: %d %v", status, claim)
	}
	_, after := testutil.Do(t, handler, http.MethodGet, path+"?round=hr", nil)
	if left := after["questions"].([]any)[2].(map[string]any)["answer"].([]any); len(left) != 1 || after["edited_at"] == nil || len(after["pitch"].([]any)) != 3 {
		t.Fatalf("the sentence is taken out of the prep: %v", after)
	}
	_, same := testutil.Do(t, handler, http.MethodPost, "/api/v1/refused-claims", map[string]any{"text": answer, "interview_prep_id": prep["id"]})
	if same["id"] != claim["id"] {
		t.Fatalf("a claim refused twice is kept once: %v %v", same, claim)
	}
	status, second := testutil.Do(t, handler, http.MethodPost, "/api/v1/refused-claims", map[string]any{"text": pitch, "interview_prep_id": prep["id"]})
	if _, after = testutil.Do(t, handler, http.MethodGet, path+"?round=hr", nil); status != http.StatusCreated || len(after["pitch"].([]any)) != 2 {
		t.Fatalf("a pitch sentence: %d %v", status, after)
	}
	if status, list := doList(t, handler, http.MethodGet, "/api/v1/refused-claims"); status != http.StatusOK || len(list) != 2 {
		t.Fatalf("list: %d %v", status, list)
	}

	kit.author.mu.Lock()
	kit.author.release = make(chan struct{})
	kit.author.mu.Unlock()
	close(kit.author.release)
	testutil.Do(t, handler, http.MethodPost, path, map[string]any{"round": "hr"})
	rewritten := settled(t, handler, path+"?round=hr")
	equal(t, kit.author.sources[1].Refused, []string{strings.ToUpper(answer), pitch})
	if len(rewritten["pitch"].([]any)) != 2 || len(rewritten["questions"].([]any)[2].(map[string]any)["answer"].([]any)) != 1 {
		t.Fatalf("a refused claim is not written again: %v", rewritten)
	}

	claimPath := "/api/v1/refused-claims/" + second["id"].(string)
	if status, _ := testutil.Do(t, handler, http.MethodDelete, claimPath, nil); status != http.StatusNoContent {
		t.Fatalf("delete: %d", status)
	}
	if status, _ := testutil.Do(t, handler, http.MethodDelete, claimPath, nil); status != http.StatusNotFound {
		t.Fatalf("delete again: %d", status)
	}
	if status, _ := testutil.Do(t, handler, http.MethodDelete, "/api/v1/refused-claims/nope", nil); status != http.StatusUnprocessableEntity {
		t.Fatalf("bad id: %d", status)
	}
	kit.preps.mu.Lock()
	kit.preps.fail = errors.New("down")
	kit.preps.mu.Unlock()
	if status, _ := testutil.Do(t, handler, http.MethodPost, "/api/v1/refused-claims", map[string]any{"text": "Other.", "interview_prep_id": prep["id"]}); status < http.StatusInternalServerError {
		t.Fatalf("a prep store failure fails: %d", status)
	}
	kit.preps.mu.Lock()
	kit.preps.fail = nil
	kit.preps.mu.Unlock()
	kit.stories.mu.Lock()
	kit.stories.fail = errors.New("down")
	kit.stories.mu.Unlock()
	for _, tc := range []struct {
		method, path string
		body         any
	}{{http.MethodGet, "/api/v1/refused-claims", nil}, {http.MethodPost, "/api/v1/refused-claims", map[string]any{"text": "Other."}},
		{http.MethodDelete, "/api/v1/refused-claims/" + uuid.NewString(), nil}} {
		if status, _ := testutil.Do(t, handler, tc.method, tc.path, tc.body); status < http.StatusInternalServerError {
			t.Fatalf("%s %s: a store failure fails: %d", tc.method, tc.path, status)
		}
	}
}

func TestInterviewPrepWithoutClaudeOrACompleteProfile(t *testing.T) {
	kit := interviewHarness(t)
	handler := kit.handler
	path := "/api/v1/jobs/" + jobID + "/interview-prep"
	until := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	for _, state := range []models.WriterStatus{{State: "off"}, {State: "no_token"}, {State: "usage_limit", LimitUntil: &until}} {
		kit.author.state = state
		status, body := testutil.Do(t, handler, http.MethodPost, path, map[string]any{"language": "ro", "round": "manager"})
		if status != http.StatusAccepted || body["status"] != "failed" || body["reason"] != state.State || body["id"] != nil || body["language"] != "ro" ||
			body["round"] != "manager" {
			t.Fatalf("%s: %d %v", state.State, status, body)
		}
		status, bank := testutil.Do(t, handler, http.MethodPost, "/api/v1/stories", map[string]any{"language": "ro"})
		if status != http.StatusAccepted || bank["status"] != "failed" || bank["reason"] != state.State {
			t.Fatalf("bank %s: %d %v", state.State, status, bank)
		}
		if state.LimitUntil != nil && (body["limit_until"] != until.Format(time.RFC3339) || bank["limit_until"] != until.Format(time.RFC3339)) {
			t.Fatalf("limit_until: %v %v", body, bank)
		}
	}
	if _, body := testutil.Do(t, handler, http.MethodGet, path+"?language=ro&round=manager", nil); body["status"] != "none" {
		t.Fatalf("a refusal at once keeps nothing: %v", body)
	}

	kit.h.sources.jobErr = apperrors.NewDependencyUnavailable("jobs")
	if status, _ := testutil.Do(t, handler, http.MethodPost, path, nil); status != http.StatusServiceUnavailable {
		t.Fatalf("jobs down: %d", status)
	}
	kit.h.sources.jobErr, kit.h.sources.profileErr = nil, apperrors.NewDependencyUnavailable("profile")
	for _, target := range []string{path, "/api/v1/stories"} {
		if status, _ := testutil.Do(t, handler, http.MethodPost, target, nil); status != http.StatusServiceUnavailable {
			t.Fatalf("profile down: %s %d", target, status)
		}
	}
	kit.h.sources.profileErr, kit.h.sources.profile = nil, models.Profile{Name: "Ana"}
	for _, target := range []string{path, "/api/v1/stories"} {
		status, body := testutil.Do(t, handler, http.MethodPost, target, nil)
		envelope, _ := body["error"].(map[string]any)
		details, _ := envelope["context"].(map[string]any)
		if status != http.StatusConflict || details["reason"] != "profile_incomplete" {
			t.Fatalf("incomplete %s: %d %v", target, status, body)
		}
	}

	bare, _ := newCvHarness(t)
	plain := bare.handler(func() *identity.IdentityContext { dev := identity.Dev(); return &dev }())
	if _, body := testutil.Do(t, plain, http.MethodGet, path, nil); body["status"] != "none" {
		t.Fatalf("no store: %v", body)
	}
	if _, body := testutil.Do(t, plain, http.MethodPost, path, nil); body["status"] != "failed" || body["reason"] != "off" {
		t.Fatalf("no writer: %v", body)
	}
	if _, body := testutil.Do(t, plain, http.MethodGet, "/api/v1/stories", nil); body["status"] != "none" {
		t.Fatalf("no bank: %v", body)
	}
	if _, body := testutil.Do(t, plain, http.MethodPost, "/api/v1/stories", nil); body["status"] != "failed" || body["reason"] != "off" {
		t.Fatalf("no bank writer: %v", body)
	}
	if status, list := doList(t, plain, http.MethodGet, "/api/v1/refused-claims"); status != http.StatusOK || len(list) != 0 {
		t.Fatalf("no claims: %d %v", status, list)
	}
	if status, _ := testutil.Do(t, plain, http.MethodPost, "/api/v1/refused-claims", map[string]any{"text": "Mine."}); status != http.StatusConflict {
		t.Fatalf("no claims kept: %d", status)
	}
	story := "/api/v1/stories/" + uuid.NewString()
	for _, tc := range []struct{ method, path string }{{http.MethodDelete, "/api/v1/interview-prep/" + uuid.NewString()}, {http.MethodDelete, story},
		{http.MethodPut, story}, {http.MethodDelete, "/api/v1/refused-claims/" + uuid.NewString()}} {
		if status, _ := testutil.Do(t, plain, tc.method, tc.path, map[string]any{"title": "T", "situation": "S", "task": "T", "action": "A", "result": "R"}); status != http.StatusNotFound {
			t.Fatalf("no store %s %s: %d", tc.method, tc.path, status)
		}
	}
	anonymous := bare.handler(nil)
	prep := "/api/v1/interview-prep/" + uuid.NewString()
	for _, tc := range []struct{ method, path string }{{http.MethodGet, path}, {http.MethodPost, path}, {http.MethodPut, prep}, {http.MethodGet, prep + "/file?format=pdf"},
		{http.MethodDelete, prep}, {http.MethodGet, "/api/v1/stories"}, {http.MethodPost, "/api/v1/stories"}, {http.MethodPut, story}, {http.MethodDelete, story},
		{http.MethodGet, "/api/v1/refused-claims"}, {http.MethodPost, "/api/v1/refused-claims"}, {http.MethodDelete, "/api/v1/refused-claims/" + uuid.NewString()}} {
		if status, _ := testutil.Do(t, anonymous, tc.method, tc.path, map[string]any{"text": "Mine.", "title": "T", "situation": "S", "task": "T", "action": "A", "result": "R"}); status != http.StatusUnauthorized {
			t.Fatalf("signed out %s %s: %d", tc.method, tc.path, status)
		}
	}
}

// doList is testutil.Do for an answer that is a JSON list.
func doList(t *testing.T, handler http.Handler, method, url string) (int, []any) {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(method, url, nil))
	list := []any{}
	if err := json.Unmarshal(recorder.Body.Bytes(), &list); err != nil && recorder.Code == http.StatusOK {
		t.Fatalf("%s %s: %q", method, url, recorder.Body.String())
	}
	return recorder.Code, list
}
