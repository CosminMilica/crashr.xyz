package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"cv/internal/a2ui"
	"cv/internal/apperrors"
	"cv/internal/identity"
	"cv/internal/models"
	"cv/internal/routes"
	"cv/internal/services"
	"cv/internal/writer"
	"cv/tests/testutil"
)

// memoryPractices keeps practice sessions and their messages in memory.
type memoryPractices struct {
	mu       sync.Mutex
	sessions map[uuid.UUID]*models.PracticeSession
	messages map[uuid.UUID][]models.PracticeMessage
	fail     error
}

func newMemoryPractices() *memoryPractices {
	return &memoryPractices{sessions: map[uuid.UUID]*models.PracticeSession{}, messages: map[uuid.UUID][]models.PracticeMessage{}}
}

func copySession(session *models.PracticeSession) *models.PracticeSession {
	copied := *session
	copied.Questions, copied.Answers = slices.Clone(session.Questions), slices.Clone(session.Answers)
	return &copied
}

func (m *memoryPractices) LatestPractice(_ context.Context, _ identity.IdentityContext, jobID uuid.UUID, language, round string) (*models.PracticeSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var latest *models.PracticeSession
	for _, session := range m.sessions {
		if session.JobID == jobID && session.Language == language && session.Round == round && (latest == nil || session.CreatedAt.After(*latest.CreatedAt)) {
			latest = session
		}
	}
	if latest == nil {
		return nil, m.fail
	}
	return copySession(latest), m.fail
}

func (m *memoryPractices) PracticeByID(_ context.Context, _ identity.IdentityContext, id uuid.UUID) (*models.PracticeSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if session, ok := m.sessions[id]; ok && m.fail == nil {
		return copySession(session), nil
	}
	return nil, m.fail
}

func (m *memoryPractices) add(id uuid.UUID, messages []json.RawMessage) {
	for _, message := range messages {
		m.messages[id] = append(m.messages[id], models.PracticeMessage{Seq: len(m.messages[id]) + 1, Message: message})
	}
}

func (m *memoryPractices) StartPractice(_ context.Context, _ identity.IdentityContext, session models.PracticeSession, messages []json.RawMessage) (*models.PracticeSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	at := time.Now()
	session.CreatedAt, session.UpdatedAt, session.Total, session.LastSeq = &at, &at, len(session.Questions), len(messages)
	m.sessions[*session.ID] = copySession(&session)
	m.add(*session.ID, messages)
	return copySession(&session), nil
}

func (m *memoryPractices) AdvancePractice(_ context.Context, _ identity.IdentityContext, id uuid.UUID, from string, at int, next models.PracticeSession,
	messages []json.RawMessage) (*models.PracticeSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	session, ok := m.sessions[id]
	if !ok || session.Status != from || session.Current != at {
		return nil, nil
	}
	now := time.Now()
	session.Status, session.Reason, session.Current, session.Answers, session.UpdatedAt = next.Status, next.Reason, next.Current, slices.Clone(next.Answers), &now
	session.LastSeq += len(messages)
	m.add(id, messages)
	return copySession(session), nil
}

func (m *memoryPractices) PracticeMessages(_ context.Context, _ identity.IdentityContext, id uuid.UUID, after int) ([]models.PracticeMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []models.PracticeMessage{}
	for _, message := range m.messages[id] {
		if message.Seq > after {
			out = append(out, message)
		}
	}
	return out, m.fail
}

// fakePracticeWriter answers each run with the next outcome the test sends.
type fakePracticeWriter struct {
	mu       sync.Mutex
	outcomes chan models.PracticeOutcome
	sources  []models.PracticeSource
}

func (f *fakePracticeWriter) Practice(_ context.Context, source models.PracticeSource) models.PracticeOutcome {
	f.mu.Lock()
	f.sources = append(f.sources, source)
	f.mu.Unlock()
	return <-f.outcomes
}

func (f *fakePracticeWriter) last() models.PracticeSource {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sources[len(f.sources)-1]
}

type practiceKit struct {
	h         *cvHarness
	preps     *memoryInterviews
	stories   *memoryStories
	practices *memoryPractices
	author    *fakePracticeWriter
	handler   http.Handler
}

func practiceHarness(t *testing.T, withWriter bool) practiceKit {
	t.Helper()
	kit := practiceKit{h: &cvHarness{repo: newMemoryCvs(), sources: newFakeSources(t), printer: &fakePrinter{}},
		preps: &memoryInterviews{kept: map[uuid.UUID]*models.InterviewPrep{}}, stories: newMemoryStories(), practices: newMemoryPractices(),
		author: &fakePracticeWriter{outcomes: make(chan models.PracticeOutcome)}}
	var author services.PracticeWriter
	if withWriter {
		author = kit.author
	}
	service := services.NewCvService(kit.h.repo, kit.h.sources, kit.h.printer, func() {}).WithInterviews(kit.preps, nil).
		WithStories(kit.stories, kit.stories).WithPractice(kit.practices, author)
	kit.handler = serveAsDev(service)
	return kit
}

func serveAsDev(service *services.CvService) http.Handler {
	router := chi.NewRouter()
	routes.Register(router, routes.Deps{DB: okPinger{}, Cvs: service, Writer: writer.New(nil)})
	dev := identity.Dev()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		router.ServeHTTP(w, r.WithContext(identity.WithContext(r.Context(), dev)))
	})
}

// readyPrep keeps a ready prep of round for the seed job with count questions.
func (k practiceKit) readyPrep(round string, count int) {
	questions := []models.InterviewQuestion{}
	for i := range count {
		source := models.FromRound
		if i == 0 {
			source = models.FromAd
		}
		questions = append(questions, models.InterviewQuestion{ID: "q" + string(rune('1'+i)), Text: "Question " + string(rune('A'+i)) + "?", Why: "Because.", Source: source})
	}
	id, at := uuid.New(), time.Now()
	k.preps.mu.Lock()
	defer k.preps.mu.Unlock()
	k.preps.kept[id] = &models.InterviewPrep{ID: &id, JobID: uuid.MustParse(jobID), Language: "en", Round: round, Status: models.InterviewReady, UpdatedAt: &at,
		Written: &models.InterviewWritten{InterviewContent: models.InterviewContent{Questions: questions}}}
}

func action(surface, name string, context map[string]any) map[string]any {
	return map[string]any{"version": "1.0", "action": map[string]any{"name": name, "surfaceId": surface, "sourceComponentId": name,
		"timestamp": "2026-12-10T10:00:00Z", "context": context}}
}

// practiceSettled polls the session's messages until it is no longer thinking.
func practiceSettled(t *testing.T, handler http.Handler, id string) map[string]any {
	t.Helper()
	for range 2000 {
		if _, body := testutil.Do(t, handler, http.MethodGet, "/api/v1/practice/"+id+"/messages", nil); body["status"] != models.SessionThinking {
			return body
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("practice %s is still thinking", id)
	return nil
}

// lastScreen is the last updateComponents of a messages answer, validated.
func lastScreen(t *testing.T, body map[string]any) string {
	t.Helper()
	screen := ""
	for _, item := range body["messages"].([]any) {
		raw, _ := json.Marshal(item.(map[string]any)["message"])
		if err := a2ui.Validate(raw); err != nil {
			t.Fatalf("%v: %s", err, raw)
		}
		if strings.Contains(string(raw), "updateComponents") {
			screen = string(raw)
		}
	}
	return screen
}

func errorReason(body map[string]any) any {
	envelope, _ := body["error"].(map[string]any)
	details, _ := envelope["context"].(map[string]any)
	return details["reason"]
}

func TestPracticeThroughRoutes(t *testing.T) {
	kit := practiceHarness(t, true)
	handler := kit.handler
	path := "/api/v1/jobs/" + jobID + "/practice"
	status, none := testutil.Do(t, handler, http.MethodGet, path, nil)
	if status != http.StatusOK || none["status"] != "none" || none["id"] != nil || none["job_id"] != jobID || none["round"] != "other" ||
		none["language"] != "en" || none["total"] != float64(0) || none["last_seq"] != float64(0) || none["created_at"] != nil {
		t.Fatalf("none: %d %v", status, none)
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
		{http.MethodPost, "/api/v1/jobs/nope/practice", nil, "job_id"},
		{http.MethodGet, "/api/v1/practice/nope/messages", nil, "id"},
		{http.MethodPost, "/api/v1/practice/nope/actions", map[string]any{}, "id"},
	} {
		if status, body := testutil.Do(t, handler, tc.method, tc.path, tc.body); status != http.StatusUnprocessableEntity || errorField(body) != tc.field {
			t.Fatalf("%s %s: %d %v", tc.method, tc.path, status, body)
		}
	}
	if status, _ := testutil.Do(t, handler, http.MethodPost, path, "{"); status != http.StatusUnprocessableEntity {
		t.Fatalf("bad JSON: %d", status)
	}
	if status, body := testutil.Do(t, handler, http.MethodPost, path, map[string]any{"round": "technical"}); status != http.StatusConflict ||
		errorReason(body) != "prep_not_ready" {
		t.Fatalf("no prep: %d %v", status, body)
	}

	kit.readyPrep(models.RoundTechnical, 9)
	status, session := testutil.Do(t, handler, http.MethodPost, path, map[string]any{"round": "technical"})
	if status != http.StatusCreated || session["status"] != "asking" || session["round"] != "technical" || session["language"] != "en" ||
		session["current"] != float64(0) || session["total"] != float64(8) || session["last_seq"] != float64(3) || session["created_at"] == nil {
		t.Fatalf("started: %d %v", status, session)
	}
	id := session["id"].(string)
	surface, messages := "practice-"+id, "/api/v1/practice/"+id+"/messages"
	actions := "/api/v1/practice/" + id + "/actions"
	status, first := testutil.Do(t, handler, http.MethodGet, messages+"?after=0", nil)
	if status != http.StatusOK || first["status"] != "asking" || first["last_seq"] != float64(3) || len(first["messages"].([]any)) != 3 {
		t.Fatalf("messages: %d %v", status, first)
	}
	if screen := lastScreen(t, first); !strings.Contains(screen, `"text":"Question A?"`) || !strings.Contains(screen, `"total":8`) {
		t.Fatalf("first question: %s", screen)
	}
	if first["messages"].([]any)[0].(map[string]any)["seq"] != float64(1) {
		t.Fatalf("seq: %v", first["messages"])
	}
	if _, rest := testutil.Do(t, handler, http.MethodGet, messages+"?after=2", nil); len(rest["messages"].([]any)) != 1 {
		t.Fatalf("after 2: %v", rest)
	}
	for _, after := range []string{"-1", "x"} {
		if status, body := testutil.Do(t, handler, http.MethodGet, messages+"?after="+after, nil); status != http.StatusUnprocessableEntity || errorField(body) != "after" {
			t.Fatalf("after=%s: %d %v", after, status, body)
		}
	}
	unknown := "/api/v1/practice/" + uuid.NewString()
	if status, _ := testutil.Do(t, handler, http.MethodGet, unknown+"/messages", nil); status != http.StatusNotFound {
		t.Fatalf("unknown messages: %d", status)
	}
	if status, _ := testutil.Do(t, handler, http.MethodPost, unknown+"/actions", action("practice-"+strings.TrimPrefix(unknown, "/api/v1/practice/"), "skip", nil)); status != http.StatusNotFound {
		t.Fatalf("unknown actions: %d", status)
	}

	wrongVersion := action(surface, "skip", nil)
	wrongVersion["version"] = "0.9"
	for _, tc := range []struct {
		body  any
		field string
	}{
		{wrongVersion, "version"},
		{map[string]any{"version": "1.0"}, "action"},
		{action("practice-"+uuid.NewString(), "skip", nil), "surfaceId"},
		{action(surface, "dance", nil), "name"},
		{action(surface, "submit_answer", map[string]any{"answer": "  "}), "answer"},
		{action(surface, "submit_answer", map[string]any{"answer": 42}), "answer"},
		{action(surface, "submit_answer", map[string]any{"answer": strings.Repeat("a", 3001)}), "answer"},
	} {
		if status, body := testutil.Do(t, handler, http.MethodPost, actions, tc.body); status != http.StatusUnprocessableEntity || errorField(body) != tc.field {
			t.Fatalf("%v: %d %v", tc.body, status, body)
		}
	}
	if status, _ := testutil.Do(t, handler, http.MethodPost, actions, "{"); status != http.StatusUnprocessableEntity {
		t.Fatalf("bad JSON: %d", status)
	}
	for _, name := range []string{"next", "retry"} {
		if status, _ := testutil.Do(t, handler, http.MethodPost, actions, action(surface, name, nil)); status != http.StatusConflict {
			t.Fatalf("%s while asking: %d", name, status)
		}
	}

	kit.stories.claims = []models.RefusedClaim{{ID: uuid.New(), Text: "I led a team of 20."}}
	status, acted := testutil.Do(t, handler, http.MethodPost, actions, action(surface, "submit_answer", map[string]any{"answer": " " + practiceAnswer + " "}))
	if status != http.StatusAccepted || acted["status"] != "thinking" || acted["last_seq"] != float64(4) {
		t.Fatalf("submitted: %d %v", status, acted)
	}
	for _, name := range []string{"submit_answer", "finish", "skip"} {
		if status, _ := testutil.Do(t, handler, http.MethodPost, actions, action(surface, name, map[string]any{"answer": "Again."})); status != http.StatusConflict {
			t.Fatalf("%s while thinking: %d", name, status)
		}
	}
	if _, latest := testutil.Do(t, handler, http.MethodGet, path+"?round=technical", nil); latest["status"] != "thinking" || latest["id"] != id {
		t.Fatalf("latest: %v", latest)
	}
	_, thinking := testutil.Do(t, handler, http.MethodGet, messages+"?after=3", nil)
	if screen := lastScreen(t, thinking); !strings.Contains(screen, `"state":"thinking"`) || !strings.Contains(screen, `"text":"`+practiceAnswer+`"`) {
		t.Fatalf("thinking screen: %s", screen)
	}
	feedback := models.PracticeFeedback{Verdict: "solid", Landed: []string{"You named the pipelines."}, Sharpen: []string{}, Stronger: []string{"I build pipelines."}}
	kit.author.outcomes <- models.PracticeOutcome{Feedback: &feedback}
	settled := practiceSettled(t, handler, id)
	if settled["status"] != "feedback" || settled["last_seq"] != float64(5) {
		t.Fatalf("feedback: %v", settled)
	}
	if screen := lastScreen(t, settled); !strings.Contains(screen, `"verdict":"solid"`) || !strings.Contains(screen, `"name":"next"`) {
		t.Fatalf("feedback screen: %s", screen)
	}
	source := kit.author.last()
	equal(t, source.Question, models.PracticeQuestion{Text: "Question A?", Why: "Because.", Source: "ad"})
	equal(t, source.Answer, practiceAnswer)
	equal(t, source.Round, models.RoundTechnical)
	equal(t, source.Refused, []string{"I led a team of 20."})
	equal(t, source.Job.ID.String(), jobID)
	if source.CV != nil || source.Profile.Name == "" {
		t.Fatalf("sources: %+v", source)
	}

	if status, acted = testutil.Do(t, handler, http.MethodPost, actions, action(surface, "next", nil)); status != http.StatusAccepted || acted["status"] != "asking" {
		t.Fatalf("next: %d %v", status, acted)
	}
	_, second := testutil.Do(t, handler, http.MethodGet, messages+"?after=5", nil)
	if screen := lastScreen(t, second); len(second["messages"].([]any)) != 2 || !strings.Contains(screen, `"text":"Question B?"`) || !strings.Contains(screen, `"number":2`) {
		t.Fatalf("second question: %v", second)
	}
	testutil.Do(t, handler, http.MethodPost, actions, action(surface, "submit_answer", map[string]any{"answer": "My second answer."}))
	kit.author.outcomes <- models.PracticeOutcome{Reason: models.UsageLimit}
	failed := practiceSettled(t, handler, id)
	if failed["status"] != "failed" || failed["reason"] != "usage_limit" {
		t.Fatalf("failed: %v", failed)
	}
	if screen := lastScreen(t, failed); !strings.Contains(screen, `"reason":"usage_limit"`) || !strings.Contains(screen, `"name":"retry"`) {
		t.Fatalf("failed screen: %s", screen)
	}
	if status, acted = testutil.Do(t, handler, http.MethodPost, actions, action(surface, "retry", nil)); status != http.StatusAccepted || acted["status"] != "thinking" {
		t.Fatalf("retry: %d %v", status, acted)
	}
	kit.author.outcomes <- models.PracticeOutcome{Feedback: &models.PracticeFeedback{Verdict: "gap", Stronger: []string{"I maintain pipelines."}}}
	if again := practiceSettled(t, handler, id); again["status"] != "feedback" {
		t.Fatalf("retried: %v", again)
	}
	equal(t, kit.author.last().Answer, "My second answer.")
	testutil.Do(t, handler, http.MethodPost, actions, action(surface, "next", nil))
	if status, acted = testutil.Do(t, handler, http.MethodPost, actions, action(surface, "skip", nil)); status != http.StatusAccepted || acted["status"] != "asking" {
		t.Fatalf("skip: %d %v", status, acted)
	}
	if status, acted = testutil.Do(t, handler, http.MethodPost, actions, action(surface, "finish", nil)); status != http.StatusAccepted || acted["status"] != "done" {
		t.Fatalf("finish: %d %v", status, acted)
	}
	_, done := testutil.Do(t, handler, http.MethodGet, messages, nil)
	summary := lastScreen(t, done)
	for _, want := range []string{`{"number":1,"text":"Question A?","verdict":"solid"}`, `{"number":2,"text":"Question B?","verdict":"gap"}`,
		`{"number":3,"text":"Question C?","verdict":"skipped"}`, `{"number":8,"text":"Question H?","verdict":"skipped"}`} {
		if !strings.Contains(summary, want) {
			t.Fatalf("summary lacks %s: %s", want, summary)
		}
	}
	if _, latest := testutil.Do(t, handler, http.MethodGet, path+"?round=technical", nil); latest["status"] != "done" || latest["current"] != float64(8) {
		t.Fatalf("done: %v", latest)
	}
	for _, name := range []string{"skip", "finish", "next"} {
		if status, _ := testutil.Do(t, handler, http.MethodPost, actions, action(surface, name, nil)); status != http.StatusConflict {
			t.Fatalf("%s when done: %d", name, status)
		}
	}

	_, fresh := testutil.Do(t, handler, http.MethodPost, path, map[string]any{"round": "technical"})
	if _, latest := testutil.Do(t, handler, http.MethodGet, path+"?round=technical", nil); fresh["id"] == id || latest["id"] != fresh["id"] {
		t.Fatalf("a new session: %v %v", fresh, latest)
	}
}

func TestAPracticeSessionWalksToTheEndAndSurvivesAStoppedService(t *testing.T) {
	kit := practiceHarness(t, true)
	handler := kit.handler
	kit.readyPrep(models.RoundHR, 2)
	path := "/api/v1/jobs/" + jobID + "/practice"
	_, session := testutil.Do(t, handler, http.MethodPost, path, map[string]any{"round": "hr", "language": "en"})
	id := session["id"].(string)
	surface, actions := "practice-"+id, "/api/v1/practice/"+id+"/actions"
	testutil.Do(t, handler, http.MethodPost, actions, action(surface, "skip", nil))
	if status, acted := testutil.Do(t, handler, http.MethodPost, actions, action(surface, "skip", nil)); status != http.StatusAccepted || acted["status"] != "done" {
		t.Fatalf("skipping the last question ends it: %d %v", status, acted)
	}

	_, session = testutil.Do(t, handler, http.MethodPost, path, map[string]any{"round": "hr"})
	id = session["id"].(string)
	surface, actions = "practice-"+id, "/api/v1/practice/"+id+"/actions"
	parsed := uuid.MustParse(id)
	kit.practices.mu.Lock()
	old := time.Now().Add(-time.Hour)
	stale := kit.practices.sessions[parsed]
	stale.Status, stale.UpdatedAt = models.SessionThinking, &old
	stale.Answers[0].Answer = "Left mid-way."
	kit.practices.mu.Unlock()
	failed := practiceSettled(t, handler, id)
	if failed["status"] != "failed" || failed["reason"] != "claude_failed" || failed["last_seq"] != float64(4) {
		t.Fatalf("a session left thinking by a stopped service: %v", failed)
	}
	if screen := lastScreen(t, failed); !strings.Contains(screen, `"text":"Left mid-way."`) || !strings.Contains(screen, `"state":"failed"`) {
		t.Fatalf("failed screen: %s", screen)
	}
	if _, latest := testutil.Do(t, handler, http.MethodGet, path+"?round=hr", nil); latest["status"] != "failed" || latest["last_seq"] != float64(4) {
		t.Fatalf("read failed once: %v", latest)
	}
	if status, acted := testutil.Do(t, handler, http.MethodPost, actions, action(surface, "skip", nil)); status != http.StatusAccepted || acted["status"] != "asking" {
		t.Fatalf("skip after a failure: %d %v", status, acted)
	}

	kit.h.sources.jobErr = apperrors.NewDependencyUnavailable("jobs")
	if status, _ := testutil.Do(t, handler, http.MethodPost, actions, action(surface, "submit_answer", map[string]any{"answer": "Yes."})); status != http.StatusServiceUnavailable {
		t.Fatalf("jobs down: %d", status)
	}
	kit.h.sources.jobErr = nil
	kit.stories.mu.Lock()
	kit.stories.fail = errors.New("down")
	kit.stories.mu.Unlock()
	if status, _ := testutil.Do(t, handler, http.MethodPost, actions, action(surface, "submit_answer", map[string]any{"answer": "Yes."})); status != http.StatusAccepted {
		t.Fatalf("submitted: %d", status)
	}
	if failed := practiceSettled(t, handler, id); failed["status"] != "failed" || failed["reason"] != "claude_failed" {
		t.Fatalf("sources unread: %v", failed)
	}
	kit.stories.mu.Lock()
	kit.stories.fail = nil
	kit.stories.mu.Unlock()

	kit.practices.mu.Lock()
	kit.practices.fail = errors.New("down")
	kit.practices.mu.Unlock()
	for _, call := range []struct{ method, path string }{{http.MethodGet, path}, {http.MethodPost, path}, {http.MethodGet, "/api/v1/practice/" + id + "/messages"}} {
		if status, _ := testutil.Do(t, handler, call.method, call.path, map[string]any{"round": "hr"}); status != http.StatusInternalServerError {
			t.Fatalf("%s %s with the store down: %d", call.method, call.path, status)
		}
	}
}

func TestPracticeWithoutAWriterOrAStore(t *testing.T) {
	kit := practiceHarness(t, false)
	kit.readyPrep(models.RoundOther, 1)
	_, session := testutil.Do(t, kit.handler, http.MethodPost, "/api/v1/jobs/"+jobID+"/practice", nil)
	id := session["id"].(string)
	testutil.Do(t, kit.handler, http.MethodPost, "/api/v1/practice/"+id+"/actions", action("practice-"+id, "submit_answer", map[string]any{"answer": "Yes."}))
	if failed := practiceSettled(t, kit.handler, id); failed["status"] != "failed" || failed["reason"] != "off" {
		t.Fatalf("without Claude: %v", failed)
	}

	h := &cvHarness{repo: newMemoryCvs(), sources: newFakeSources(t), printer: &fakePrinter{}}
	bare := serveAsDev(services.NewCvService(h.repo, h.sources, h.printer, func() {}))
	if status, none := testutil.Do(t, bare, http.MethodGet, "/api/v1/jobs/"+jobID+"/practice?round=final&language=ro", nil); status != http.StatusOK ||
		none["status"] != "none" || none["round"] != "final" || none["language"] != "ro" {
		t.Fatalf("none: %d %v", status, none)
	}
	if status, _ := testutil.Do(t, bare, http.MethodPost, "/api/v1/jobs/"+jobID+"/practice", nil); status != http.StatusConflict {
		t.Fatalf("not kept: %d", status)
	}
	other := uuid.NewString()
	if status, _ := testutil.Do(t, bare, http.MethodGet, "/api/v1/practice/"+other+"/messages", nil); status != http.StatusNotFound {
		t.Fatalf("messages: %d", status)
	}
	if status, _ := testutil.Do(t, bare, http.MethodPost, "/api/v1/practice/"+other+"/actions", action("practice-"+other, "finish", nil)); status != http.StatusNotFound {
		t.Fatalf("actions: %d", status)
	}
}
