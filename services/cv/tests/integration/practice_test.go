package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"cv/internal/a2ui"
	"cv/internal/app"
	"cv/internal/config"
	"cv/internal/data/repositories"
	"cv/internal/identity"
	"cv/internal/models"
	"cv/internal/writer"
	"cv/migrations"
	"cv/tests/testutil"
)

func practiceSession(job uuid.UUID, round string) models.PracticeSession {
	id := uuid.New()
	return models.PracticeSession{ID: &id, JobID: job, Round: round, Language: "en", Status: models.SessionAsking,
		Questions: []models.PracticeQuestion{{Text: "Why this role?", Why: "The ad.", Source: "ad"}, {Text: "Tell us about a failure.", Source: "round"}}}
}

func TestPracticeSessionsAndTheirMessagesAreKeptPerOwner(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgCvRepository(pool).WithScope(bindTenant(pool))
	me, other := identity.New(uuid.New(), uuid.NewString()), identity.New(uuid.New(), uuid.NewString())
	job := uuid.New()
	if session, err := repo.LatestPractice(ctx, me, job, "en", "hr"); err != nil || session != nil {
		t.Fatalf("none yet: %+v %v", session, err)
	}
	first := practiceSession(job, "hr")
	started, err := repo.StartPractice(ctx, me, first, []json.RawMessage{json.RawMessage(`{"a":1}`), json.RawMessage(`{"b":2}`)})
	if err != nil || *started.ID != *first.ID || started.Status != models.SessionAsking || started.Total != 2 || started.LastSeq != 2 ||
		started.Current != 0 || len(started.Answers) != 2 || started.CreatedAt == nil || started.UpdatedAt == nil || started.Questions[1].Source != "round" {
		t.Fatalf("started: %+v %v", started, err)
	}
	time.Sleep(5 * time.Millisecond)
	second, err := repo.StartPractice(ctx, me, practiceSession(job, "hr"), []json.RawMessage{json.RawMessage(`{"c":3}`)})
	if err != nil {
		t.Fatal(err)
	}
	if latest, err := repo.LatestPractice(ctx, me, job, "en", "hr"); err != nil || *latest.ID != *second.ID {
		t.Fatalf("the newest: %+v %v", latest, err)
	}
	if technical, err := repo.LatestPractice(ctx, me, job, "en", "technical"); err != nil || technical != nil {
		t.Fatalf("per round: %+v %v", technical, err)
	}

	feedback := &models.PracticeFeedback{Verdict: "solid", Landed: []string{"Clear."}, Sharpen: []string{}, Stronger: []string{"I build pipelines."}}
	next := models.PracticeSession{Status: models.SessionFeedback, Current: 0,
		Answers: []models.PracticeTurn{{Answer: "Because.", Verdict: "solid", Feedback: feedback}, {}}}
	moved, err := repo.AdvancePractice(ctx, me, *first.ID, models.SessionAsking, 0, next, []json.RawMessage{json.RawMessage(`{"d":4}`)})
	if err != nil || moved.Status != models.SessionFeedback || moved.LastSeq != 3 || moved.Answers[0].Feedback.Stronger[0] != "I build pipelines." ||
		!moved.UpdatedAt.After(*started.UpdatedAt) {
		t.Fatalf("moved: %+v %v", moved, err)
	}
	if stale, err := repo.AdvancePractice(ctx, me, *first.ID, models.SessionAsking, 0, next, []json.RawMessage{json.RawMessage(`{"e":5}`)}); err != nil || stale != nil {
		t.Fatalf("a session that moved on is not moved again: %+v %v", stale, err)
	}
	if stale, err := repo.AdvancePractice(ctx, me, *first.ID, models.SessionFeedback, 1, next, nil); err != nil || stale != nil {
		t.Fatalf("only at its question: %+v %v", stale, err)
	}
	messages, err := repo.PracticeMessages(ctx, me, *first.ID, 1)
	if err != nil || len(messages) != 2 || messages[0].Seq != 2 || messages[1].Seq != 3 || string(messages[1].Message) != `{"d": 4}` {
		t.Fatalf("messages after 1: %+v %v", messages, err)
	}
	if none, err := repo.PracticeMessages(ctx, me, *first.ID, 3); err != nil || none == nil || len(none) != 0 {
		t.Fatalf("nothing after the last: %+v %v", none, err)
	}

	if session, err := repo.PracticeByID(ctx, other, *first.ID); err != nil || session != nil {
		t.Fatalf("another person's session: %+v %v", session, err)
	}
	if session, err := repo.LatestPractice(ctx, other, job, "en", "hr"); err != nil || session != nil {
		t.Fatalf("another person's latest: %+v %v", session, err)
	}
	if moved, err := repo.AdvancePractice(ctx, other, *first.ID, models.SessionFeedback, 0, next, nil); err != nil || moved != nil {
		t.Fatalf("another person cannot move it: %+v %v", moved, err)
	}
	if messages, err := repo.PracticeMessages(ctx, other, *first.ID, 0); err != nil || len(messages) != 0 {
		t.Fatalf("another person's messages: %+v %v", messages, err)
	}
	if _, err := repo.StartPractice(ctx, me, first, nil); err == nil {
		t.Fatal("a session id is kept once")
	}
	pool.Close()
	if _, err := repo.PracticeMessages(ctx, me, *first.ID, 0); err == nil {
		t.Fatal("a closed pool fails")
	}
	if _, err := repo.AdvancePractice(ctx, me, *first.ID, models.SessionFeedback, 0, next, nil); err == nil {
		t.Fatal("a closed pool fails")
	}
}

func TestPracticeThroughTheServiceOnPostgres(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	cfg := config.Defaults()
	model := recordedClaude{analysis: json.RawMessage(`{"role":"Run the Snowflake platform","requirements":[{"name":"Terraform","importance":"must","quote":"Terraform"}]}`),
		stories: testdata(t, "agents/stories.json"), interview: testdata(t, "agents/interview.json"), practice: testdata(t, "agents/practice.json")}
	service := app.BuildWith(&cfg, pool, newSeedSources(t), writer.New(model), &pdfPrinter{})
	prep, practice := "/api/v1/jobs/"+jobID+"/interview-prep", "/api/v1/jobs/"+jobID+"/practice"

	if status, body := testutil.Do(t, service.Handler, http.MethodPost, practice, map[string]any{"round": "technical"}); status != http.StatusConflict {
		t.Fatalf("no prep yet: %d %v", status, body)
	}
	testutil.Do(t, service.Handler, http.MethodPost, prep, map[string]any{"round": "technical"})
	for range 200 {
		if _, ready := testutil.Do(t, service.Handler, http.MethodGet, prep+"?round=technical", nil); ready["status"] != "writing" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	status, session := testutil.Do(t, service.Handler, http.MethodPost, practice, map[string]any{"round": "technical"})
	if status != http.StatusCreated || session["status"] != "asking" || session["total"] != float64(6) || session["last_seq"] != float64(3) {
		t.Fatalf("started: %d %v", status, session)
	}
	id := session["id"].(string)
	actions, messages := "/api/v1/practice/"+id+"/actions", "/api/v1/practice/"+id+"/messages"
	submit := map[string]any{"version": "1.0", "action": map[string]any{"name": "submit_answer", "surfaceId": "practice-" + id, "sourceComponentId": "submit",
		"timestamp": "2026-12-10T10:00:00Z", "context": map[string]any{"answer": "I build pipelines for our internal services."}}}
	if status, acted := testutil.Do(t, service.Handler, http.MethodPost, actions, submit); status != http.StatusAccepted || acted["status"] != "thinking" {
		t.Fatalf("submitted: %d %v", status, acted)
	}
	var body map[string]any
	for range 200 {
		if _, body = testutil.Do(t, service.Handler, http.MethodGet, messages, nil); body["status"] != "thinking" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if body["status"] != "feedback" || body["last_seq"] != float64(5) || len(body["messages"].([]any)) != 5 {
		t.Fatalf("feedback: %v", body)
	}
	for _, item := range body["messages"].([]any) {
		raw, _ := json.Marshal(item.(map[string]any)["message"])
		if err := a2ui.Validate(raw); err != nil {
			t.Fatalf("%v: %s", err, raw)
		}
	}
	last, _ := json.Marshal(body["messages"].([]any)[4])
	if !strings.Contains(string(last), `"verdict":"solid"`) ||
		!strings.Contains(string(last), "I build and maintain the deployment pipelines for the internal services at Verde Cloud.") {
		t.Fatalf("feedback screen: %s", last)
	}
	if _, latest := testutil.Do(t, service.Handler, http.MethodGet, practice+"?round=technical", nil); latest["id"] != id || latest["status"] != "feedback" {
		t.Fatalf("latest: %v", latest)
	}
}

// A person's practice sessions and their messages are theirs alone: row-level security keeps them from every other
// tenant.
func TestRLSKeepsEachTenantsPracticeSessions(t *testing.T) {
	ctx := context.Background()
	pool := asAppRole(t, migrated(t))
	repo := repositories.NewPgCvRepository(pool).WithScope(bindTenant(pool))
	ana, bob := identity.New(uuid.New(), "ana"), identity.New(uuid.New(), "bob")
	job := uuid.New()
	session, err := repo.StartPractice(ctx, ana, practiceSession(job, "hr"), []json.RawMessage{json.RawMessage(`{"a":1}`)})
	if err != nil {
		t.Fatal(err)
	}
	if found, err := repo.PracticeByID(ctx, bob, *session.ID); err != nil || found != nil {
		t.Fatalf("bob cannot read ana's session: %+v %v", found, err)
	}
	if messages, err := repo.PracticeMessages(ctx, bob, *session.ID, 0); err != nil || len(messages) != 0 {
		t.Fatalf("bob cannot read ana's messages: %+v %v", messages, err)
	}
	if !refused(t, pool, bob.TenantID, "INSERT INTO practice_sessions (id, customer_id, subject, job_id, round, language, status, questions) VALUES ($1, $2, 'bob', $3, 'hr', 'en', 'asking', '[]')",
		uuid.New(), ana.TenantID, job) {
		t.Fatal("the database refuses a session for another tenant")
	}
	if !refused(t, pool, bob.TenantID, "INSERT INTO practice_messages (session_id, customer_id, seq, message) VALUES ($1, $2, 9, '{}')", *session.ID, ana.TenantID) {
		t.Fatal("the database refuses a message for another tenant")
	}
	for _, table := range []string{"practice_sessions", "practice_messages"} {
		var seen int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&seen); err != nil || seen != 0 {
			t.Fatalf("without a tenant nothing in %s is visible: %d %v", table, seen, err)
		}
	}
	if found, err := repo.PracticeByID(ctx, ana, *session.ID); err != nil || found == nil {
		t.Fatalf("ana reads her own: %+v %v", found, err)
	}
}

func TestThePracticeMigrationRollsBackTo111AndAppliesAgain(t *testing.T) {
	ctx := context.Background()
	schema := testutil.NewSchema(t)
	p := openMigrator(t, schema.URL, migrations.Embedded())
	runMigrate(t, p, "up")
	latest := migrationVersion(t, p)
	policies := func() int {
		var n int
		if err := schema.Admin.QueryRow(ctx, "SELECT count(*) FROM pg_policies WHERE schemaname = $1 AND tablename IN ('practice_sessions', 'practice_messages')",
			schema.Name).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if latest < 112 || !schema.HasTable(t, "practice_sessions") || !schema.HasTable(t, "practice_messages") || policies() != 2 {
		t.Fatal("up creates the practice tables with their policies")
	}
	for _, table := range []string{"practice_sessions", "practice_messages"} {
		var forced bool
		if err := schema.Admin.QueryRow(ctx, "SELECT relforcerowsecurity FROM pg_class WHERE oid = $1::regclass", schema.Name+"."+table).Scan(&forced); err != nil || !forced {
			t.Fatalf("row-level security is forced on %s: %v %v", table, forced, err)
		}
	}
	id := uuid.New()
	if _, err := schema.Admin.Exec(ctx, "INSERT INTO "+schema.Name+".practice_sessions (id, customer_id, subject, job_id, round, language, status, questions) VALUES ($1, $2, 's', $2, 'hr', 'en', 'done', '[]')",
		id, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if _, err := schema.Admin.Exec(ctx, "INSERT INTO "+schema.Name+".practice_sessions (id, customer_id, subject, job_id, round, language, status, questions) VALUES ($1, $1, 's', $1, 'hr', 'en', 'paused', '[]')",
		uuid.New()); err == nil {
		t.Fatal("an unknown status is refused")
	}
	if _, err := schema.Admin.Exec(ctx, "INSERT INTO "+schema.Name+".practice_messages (session_id, customer_id, seq, message) VALUES ($1, $1, 1, '{}')", uuid.New()); err == nil {
		t.Fatal("a message belongs to a session")
	}
	if _, err := schema.Admin.Exec(ctx, "DELETE FROM "+schema.Name+".practice_sessions WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}

	if _, err := p.DownTo(ctx, 111); err != nil {
		t.Fatal(err)
	}
	if migrationVersion(t, p) != 111 || schema.HasTable(t, "practice_sessions") || schema.HasTable(t, "practice_messages") || policies() != 0 ||
		!schema.HasTable(t, "stories") {
		t.Fatal("down to 111 removes the practice tables and their policies only")
	}
	runMigrate(t, p, "up")
	if migrationVersion(t, p) != latest || !schema.HasTable(t, "practice_sessions") || policies() != 2 {
		t.Fatal("up again restores them")
	}
}
