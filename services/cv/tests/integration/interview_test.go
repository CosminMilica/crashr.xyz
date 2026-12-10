package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"cv/internal/app"
	"cv/internal/claude"
	"cv/internal/config"
	"cv/internal/data/repositories"
	"cv/internal/identity"
	"cv/internal/models"
	"cv/internal/writer"
	"cv/migrations"
	"cv/tests/testutil"
)

// recordedClaude answers the job's analysis, the story bank, the interview prep and the practice feedback with recorded answers.
type recordedClaude struct {
	analysis, stories, interview, practice json.RawMessage
}

func (r recordedClaude) Run(_ context.Context, request claude.Request) (json.RawMessage, error) {
	switch request.Task {
	case "analyze":
		return r.analysis, nil
	case "stories":
		return r.stories, nil
	case "practice":
		return r.practice, nil
	}
	return r.interview, nil
}

func (recordedClaude) Model() string  { return "claude-sonnet-5-5" }
func (recordedClaude) HasToken() bool { return true }

// pdfPrinter plays Gotenberg.
type pdfPrinter struct{ page string }

func (p *pdfPrinter) PDF(_ context.Context, page string) ([]byte, error) {
	p.page = page
	return []byte("%PDF-fake"), nil
}

func TestInterviewPrepsAreKeptPerJobLanguageAndOwner(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgCvRepository(pool).WithScope(bindTenant(pool))
	me := identity.New(uuid.New(), uuid.NewString())
	other := identity.New(uuid.New(), uuid.NewString())
	job := uuid.New()
	if prep, err := repo.Interview(ctx, me, job, "en", "other"); err != nil || prep != nil {
		t.Fatalf("none yet: %+v %v", prep, err)
	}
	writing, err := repo.StartInterview(ctx, me, job, "en", "other")
	if err != nil || writing.ID == nil || writing.Status != models.InterviewWriting || writing.Language != "en" || writing.Round != "other" ||
		writing.JobID != job || writing.UpdatedAt == nil {
		t.Fatalf("writing: %+v %v", writing, err)
	}
	if edited, err := repo.EditInterview(ctx, me, *writing.ID, models.InterviewContent{}); err != nil || edited != nil {
		t.Fatalf("a prep being written is not edited: %+v %v", edited, err)
	}
	story := "s1"
	written := &models.InterviewWritten{InterviewContent: models.InterviewContent{
		Questions: []models.InterviewQuestion{{ID: "q1", Kind: "role", Text: "Why this role?", Why: "The ad.", Story: &story, Facts: []string{"J1"}}},
		Stories:   []models.InterviewStory{{ID: "s1", Title: "Pipelines", From: "DevOps Engineer at Verde Cloud", About: "experience:r1", Situation: "S", Task: "T", Action: "A", Result: "R", Facts: []string{"E1.B1"}}},
		Ask:       []string{"Which team?"}, Missing: []models.InterviewMissing{{Question: "Snowflake?", Hint: "Any warehouse."}},
		Sources: map[string]string{"J1": "Snowflake Administrator DevOps at Capgemini Romania"}},
		Header: models.CvDocument{Name: "Andrei Popescu"}, FileName: "Andrei_Popescu_Interview_Capgemini_Romania.pdf"}
	if err := repo.FinishInterview(ctx, me, *writing.ID, models.InterviewPrep{Status: models.InterviewReady, Written: written, Model: "m", Refused: 2}); err != nil {
		t.Fatal(err)
	}
	ready, err := repo.InterviewByID(ctx, me, *writing.ID)
	if err != nil || ready.Status != models.InterviewReady || ready.Model != "m" || ready.Refused != 2 || ready.Written.Questions[0].Text != "Why this role?" ||
		*ready.Written.Questions[0].Story != "s1" || ready.Written.Header.Name != "Andrei Popescu" || ready.Written.Sources["J1"] == "" || ready.Edited != nil || ready.EditedAt != nil {
		t.Fatalf("ready: %+v %v", ready, err)
	}
	if err := repo.FinishInterview(ctx, me, *writing.ID, models.InterviewPrep{Status: models.InterviewFailed, Reason: "claude_failed"}); err != nil {
		t.Fatal(err)
	}
	if kept, _ := repo.InterviewByID(ctx, me, *writing.ID); kept.Status != models.InterviewReady {
		t.Fatalf("only a prep being written is finished: %+v", kept)
	}
	edited, err := repo.EditInterview(ctx, me, *writing.ID, models.InterviewContent{Questions: []models.InterviewQuestion{{ID: "q1", Text: "Mine?"}}})
	if err != nil || edited.EditedAt == nil || edited.Show().Questions[0].Text != "Mine?" || edited.Written.Questions[0].Text != "Why this role?" {
		t.Fatalf("edited: %+v %v", edited, err)
	}
	romanian, err := repo.StartInterview(ctx, me, job, "ro", "other")
	if err != nil || *romanian.ID == *writing.ID {
		t.Fatalf("one prep per language: %+v %v", romanian, err)
	}
	hr, err := repo.StartInterview(ctx, me, job, "en", "hr")
	if err != nil || *hr.ID == *writing.ID || hr.Round != "hr" {
		t.Fatalf("one prep per round: %+v %v", hr, err)
	}
	if found, err := repo.Interview(ctx, me, job, "en", "hr"); err != nil || *found.ID != *hr.ID {
		t.Fatalf("the hr prep: %+v %v", found, err)
	}
	until := time.Date(2026, 12, 9, 18, 0, 0, 0, time.UTC)
	if err := repo.FinishInterview(ctx, me, *romanian.ID, models.InterviewPrep{Status: models.InterviewFailed, Reason: "usage_limit", LimitUntil: &until}); err != nil {
		t.Fatal(err)
	}
	if failed, _ := repo.Interview(ctx, me, job, "ro", "other"); failed.Reason != "usage_limit" || !failed.LimitUntil.Equal(until) || failed.Written != nil {
		t.Fatalf("failed: %+v", failed)
	}

	for _, check := range []func() (*models.InterviewPrep, error){
		func() (*models.InterviewPrep, error) { return repo.Interview(ctx, other, job, "en", "other") },
		func() (*models.InterviewPrep, error) { return repo.InterviewByID(ctx, other, *writing.ID) },
		func() (*models.InterviewPrep, error) {
			return repo.EditInterview(ctx, other, *writing.ID, models.InterviewContent{})
		},
	} {
		if prep, err := check(); err != nil || prep != nil {
			t.Fatalf("another person's prep: %+v %v", prep, err)
		}
	}
	if removed, err := repo.DeleteInterview(ctx, other, *writing.ID); err != nil || removed {
		t.Fatalf("another person cannot delete it: %v %v", removed, err)
	}

	again, err := repo.StartInterview(ctx, me, job, "en", "other")
	if err != nil || *again.ID != *writing.ID || again.Status != models.InterviewWriting || again.Written != nil || again.Edited != nil || again.EditedAt != nil {
		t.Fatalf("writing again replaces what it held and its edits: %+v %v", again, err)
	}
	if removed, err := repo.DeleteInterview(ctx, me, *writing.ID); err != nil || !removed {
		t.Fatalf("delete: %v %v", removed, err)
	}
	if prep, err := repo.Interview(ctx, me, job, "en", "other"); err != nil || prep != nil {
		t.Fatalf("deleted: %+v %v", prep, err)
	}
	pool.Close()
	if _, err := repo.Interview(ctx, me, job, "en", "other"); err == nil {
		t.Fatal("a closed pool fails")
	}
}

func TestInterviewPrepThroughTheServiceOnPostgres(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	cfg := config.Defaults()
	model := recordedClaude{analysis: json.RawMessage(`{"role":"Run the Snowflake platform","requirements":[{"name":"Terraform","importance":"must","quote":"Terraform"}]}`),
		stories: testdata(t, "agents/stories.json"), interview: testdata(t, "agents/interview.json")}
	printer := &pdfPrinter{}
	service := app.BuildWith(&cfg, pool, newSeedSources(t), writer.New(model), printer)
	path := "/api/v1/jobs/" + jobID + "/interview-prep"

	if status, none := testutil.Do(t, service.Handler, http.MethodGet, path, nil); status != http.StatusOK || none["status"] != "none" {
		t.Fatalf("none: %d %v", status, none)
	}
	status, writing := testutil.Do(t, service.Handler, http.MethodPost, path, map[string]any{"language": "en", "round": "hr"})
	if status != http.StatusAccepted || writing["status"] != "writing" || writing["id"] == nil || writing["round"] != "hr" {
		t.Fatalf("writing: %d %v", status, writing)
	}
	var ready map[string]any
	for range 200 {
		if _, ready = testutil.Do(t, service.Handler, http.MethodGet, path+"?round=hr", nil); ready["status"] != "writing" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	// The seed profile has no projects: the home lab's story is not in the bank, and the question pointing to it has none.
	if ready["status"] != "ready" || ready["id"] != writing["id"] || len(ready["questions"].([]any)) != 6 || len(ready["pitch"].([]any)) != 3 ||
		len(ready["stories"].([]any)) != 0 || ready["refused"] != float64(2) || ready["model"] != "claude-sonnet-5-5" {
		t.Fatalf("ready: %v", ready)
	}
	_, bank := testutil.Do(t, service.Handler, http.MethodGet, "/api/v1/stories", nil)
	if bank["status"] != "ready" || len(bank["stories"].([]any)) != 2 {
		t.Fatalf("the bank is written first: %v", bank)
	}
	story := bank["stories"].([]any)[0].(map[string]any)
	if ready["questions"].([]any)[0].(map[string]any)["story"] != story["id"] {
		t.Fatalf("a question points to the bank: %v", ready["questions"])
	}
	prep := "/api/v1/interview-prep/" + ready["id"].(string)
	answer := ready["questions"].([]any)[2].(map[string]any)["answer"].([]any)[0].(string)
	if status, claim := testutil.Do(t, service.Handler, http.MethodPost, "/api/v1/refused-claims", map[string]any{"text": answer, "interview_prep_id": ready["id"]}); status != http.StatusCreated ||
		claim["text"] != answer {
		t.Fatalf("refused: %d %v", status, claim)
	}
	status, edited := testutil.Do(t, service.Handler, http.MethodPut, prep, map[string]any{
		"questions": []map[string]any{{"id": "q3", "text": "My question?", "why": "Mine."}}, "ask": []string{"Mine?"}, "pitch": []string{"I am me."}})
	if status != http.StatusOK || edited["edited_at"] == nil || len(edited["questions"].([]any)) != 1 || len(edited["pitch"].([]any)) != 1 ||
		len(edited["questions"].([]any)[0].(map[string]any)["answer"].([]any)) != 1 {
		t.Fatalf("edited: %d %v", status, edited)
	}
	if status, mine := testutil.Do(t, service.Handler, http.MethodPut, "/api/v1/stories/"+story["id"].(string), map[string]any{"title": "Mine",
		"situation": "S", "task": "T", "action": "A", "result": "R", "reflection": "F"}); status != http.StatusOK || mine["edited_at"] == nil {
		t.Fatalf("story edited: %d %v", status, mine)
	}
	res := httptest.NewRecorder()
	service.Handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, prep+"/file?format=pdf&template=elegant", nil))
	if res.Code != http.StatusOK || res.Header().Get("Content-Disposition") != "attachment; filename=Andrei_Popescu_Interview_Capgemini_Romania.pdf" ||
		!strings.Contains(printer.page, "My question?") || !strings.Contains(printer.page, "Caladea") || !strings.Contains(printer.page, "Answer with:</span> Nightly backups") {
		t.Fatalf("file: %d %v", res.Code, res.Header())
	}
	if status, _ := testutil.Do(t, service.Handler, http.MethodDelete, prep, nil); status != http.StatusNoContent {
		t.Fatalf("delete: %d", status)
	}
	if status, _ := testutil.Do(t, service.Handler, http.MethodGet, prep+"/file?format=docx", nil); status != http.StatusNotFound {
		t.Fatalf("deleted: %d", status)
	}

	off := app.BuildWith(&cfg, pool, newSeedSources(t), writer.New(nil), printer)
	if status, body := testutil.Do(t, off.Handler, http.MethodPost, path, map[string]any{"language": "ro"}); status != http.StatusAccepted ||
		body["status"] != "failed" || body["reason"] != "off" {
		t.Fatalf("without Claude: %d %v", status, body)
	}
}

// A person's interview preps are theirs alone: row-level security keeps them from every other tenant.
func TestRLSKeepsEachTenantsInterviewPreps(t *testing.T) {
	ctx := context.Background()
	pool := asAppRole(t, migrated(t))
	repo := repositories.NewPgCvRepository(pool).WithScope(bindTenant(pool))
	ana, bob := identity.New(uuid.New(), "ana"), identity.New(uuid.New(), "bob")
	job := uuid.New()
	prep, err := repo.StartInterview(ctx, ana, job, "en", "other")
	if err != nil {
		t.Fatal(err)
	}
	if found, err := repo.InterviewByID(ctx, bob, *prep.ID); err != nil || found != nil {
		t.Fatalf("bob cannot read ana's prep: %+v %v", found, err)
	}
	if found, err := repo.Interview(ctx, bob, job, "en", "other"); err != nil || found != nil {
		t.Fatalf("bob cannot find ana's prep by job: %+v %v", found, err)
	}
	if removed, err := repo.DeleteInterview(ctx, bob, *prep.ID); err != nil || removed {
		t.Fatalf("bob cannot delete ana's prep: %v %v", removed, err)
	}
	if !refused(t, pool, bob.TenantID, "UPDATE interview_preps SET customer_id = $1", bob.TenantID) &&
		!refused(t, pool, bob.TenantID, "INSERT INTO interview_preps (customer_id, subject, job_id, language, status) VALUES ($1, 'bob', $2, 'en', 'writing')",
			ana.TenantID, uuid.New()) {
		t.Fatal("the database refuses preps for another tenant")
	}
	var seen int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM interview_preps").Scan(&seen); err != nil || seen != 0 {
		t.Fatalf("without a tenant no prep is visible: %d %v", seen, err)
	}
	if found, err := repo.InterviewByID(ctx, ana, *prep.ID); err != nil || found == nil {
		t.Fatalf("ana reads her own: %+v %v", found, err)
	}
}

func TestTheInterviewPrepMigrationRollsBackAndAppliesAgain(t *testing.T) {
	schema := testutil.NewSchema(t)
	p := openMigrator(t, schema.URL, migrations.Embedded())
	runMigrate(t, p, "up")
	latest := migrationVersion(t, p)
	if latest < 109 || !schema.HasTable(t, "interview_preps") {
		t.Fatal("up creates interview_preps")
	}
	policies := func() int {
		var n int
		if err := schema.Admin.QueryRow(context.Background(), "SELECT count(*) FROM pg_policies WHERE schemaname = $1 AND tablename = 'interview_preps'",
			schema.Name).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	var forced bool
	if err := schema.Admin.QueryRow(context.Background(), "SELECT relforcerowsecurity FROM pg_class WHERE oid = $1::regclass",
		schema.Name+".interview_preps").Scan(&forced); err != nil || !forced || policies() != 1 {
		t.Fatalf("row-level security is forced with one policy: %v %v", forced, err)
	}
	if _, err := p.DownTo(context.Background(), 108); err != nil {
		t.Fatal(err)
	}
	if migrationVersion(t, p) != 108 || schema.HasTable(t, "interview_preps") || policies() != 0 {
		t.Fatal("down to 108 removes the table and its policy")
	}
	runMigrate(t, p, "up")
	if migrationVersion(t, p) != latest || !schema.HasTable(t, "interview_preps") || policies() != 1 {
		t.Fatal("up again restores it")
	}
}
