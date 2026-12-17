package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"cv/internal/app"
	"cv/internal/apperrors"
	"cv/internal/config"
	"cv/internal/data/repositories"
	"cv/internal/identity"
	"cv/internal/models"
	"cv/internal/writer"
	"cv/tests/testutil"
)

const jobID = "00000000-0000-4000-8000-000000000001"

func testdata(t *testing.T, name string) json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile("../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// seedSources serves the sample profile and the first seed job.
type seedSources struct {
	profile json.RawMessage
	job     json.RawMessage
}

func newSeedSources(t *testing.T) seedSources {
	var jobs []json.RawMessage
	if err := json.Unmarshal(testdata(t, "jobs.json"), &jobs); err != nil {
		t.Fatal(err)
	}
	return seedSources{profile: testdata(t, "profile.json"), job: jobs[0]}
}

func (s seedSources) Photo(context.Context) ([]byte, string, error) { return nil, "", nil }

func (s seedSources) Profile(context.Context) (models.Profile, json.RawMessage, error) {
	var profile models.Profile
	err := json.Unmarshal(s.profile, &profile)
	return profile, s.profile, err
}

func (s seedSources) RoleSimilarity(context.Context, uuid.UUID, []string) *float64 { return nil }

func (s seedSources) Job(_ context.Context, id uuid.UUID) (models.Job, json.RawMessage, error) {
	var job models.Job
	if err := json.Unmarshal(s.job, &job); err != nil || job.ID != id {
		return job, nil, apperrors.NewNotFound("Job", id.String())
	}
	return job, s.job, nil
}

// newCv queues a CV of the seed job's snapshots under a job of its own, so no other CV waits for the same job.
func newCv(t *testing.T, repo *repositories.PgCvRepository, ident identity.IdentityContext) *models.Cv {
	t.Helper()
	cv, err := createCv(repo, ident, uuid.New(), "en")
	if err != nil {
		t.Fatal(err)
	}
	return cv
}

func createCv(repo *repositories.PgCvRepository, ident identity.IdentityContext, job uuid.UUID, language string) (*models.Cv, error) {
	raw, err := os.ReadFile("../testdata/jobs.json")
	if err != nil {
		return nil, err
	}
	var jobs []json.RawMessage
	if err := json.Unmarshal(raw, &jobs); err != nil {
		return nil, err
	}
	profile, err := os.ReadFile("../testdata/profile.json")
	if err != nil {
		return nil, err
	}
	sources := seedSources{profile: profile, job: jobs[0]}
	return repo.Create(context.Background(), ident, repositories.NewCv{
		JobID:           job,
		Request:         models.CvRequest{JobID: job.String(), SkipRoles: []string{}, Focus: []string{}, Confirmed: []int{1}, Language: language},
		ProfileSnapshot: sources.profile,
		JobSnapshot:     sources.job,
		JobTitle:        "Snowflake Administrator DevOps",
		Company:         "Capgemini Romania",
		FileName:        "Andrei_Popescu_CV_Capgemini_Romania.pdf",
	})
}

func TestCvRepositoryIsScopedToTheCaller(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgCvRepository(pool).WithScope(bindTenant(pool))
	me := identity.New(uuid.New(), uuid.NewString())
	other := identity.New(uuid.New(), uuid.NewString())
	first, err := createCv(repo, me, uuid.MustParse(jobID), "en")
	if err != nil {
		t.Fatal(err)
	}
	second, err := createCv(repo, me, uuid.MustParse(jobID), "ro")
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != models.StatusQueued || first.Tailored != nil || first.Preview != nil || first.Highlights != nil {
		t.Fatalf("a new CV is queued and unwritten: %+v", first)
	}
	if found, err := repo.Get(ctx, other, first.ID); err != nil || found != nil {
		t.Fatalf("another person's read: %v %v", found, err)
	}
	if items, err := repo.List(ctx, other, nil); err != nil || len(items) != 0 {
		t.Fatalf("another person's list: %v %v", items, err)
	}
	if removed, err := repo.Delete(ctx, other, first.ID); err != nil || removed {
		t.Fatalf("another person's delete: %v %v", removed, err)
	}
	job := uuid.MustParse(jobID)
	items, err := repo.List(ctx, me, &job)
	if err != nil || len(items) != 2 || items[0].ID != second.ID {
		t.Fatalf("newest first: %v %v", items, err)
	}
	unknown := uuid.New()
	if items, err := repo.List(ctx, me, &unknown); err != nil || len(items) != 0 {
		t.Fatalf("another job: %v %v", items, err)
	}
	if removed, err := repo.Delete(ctx, me, first.ID); err != nil || !removed {
		t.Fatalf("delete: %v %v", removed, err)
	}
	if found, err := repo.Get(ctx, me, first.ID); err != nil || found != nil {
		t.Fatalf("deleted: %v %v", found, err)
	}
}

func TestQueueTakesTheOldestAndRecoversWhatAStoppedWorkerLeft(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgCvRepository(pool)
	me := identity.New(uuid.New(), uuid.NewString())
	first, second := newCv(t, repo, me), newCv(t, repo, me)

	claimed, err := repo.Claim(ctx)
	if err != nil || claimed.ID != first.ID || claimed.Profile.Name != "Andrei Popescu" || claimed.Job.Title != "Snowflake Administrator DevOps" ||
		claimed.Request.Confirmed[0] != 1 {
		t.Fatalf("oldest first, with its snapshots: %+v %v", claimed, err)
	}
	if next, err := repo.Claim(ctx); err != nil || next.ID != second.ID {
		t.Fatalf("then the next: %v %v", next, err)
	}
	if none, err := repo.Claim(ctx); err != nil || none != nil {
		t.Fatalf("an empty queue: %v %v", none, err)
	}
	someone := identity.New(uuid.New(), uuid.NewString())
	broken := newCv(t, repo, someone)
	if _, err := pool.Exec(ctx, "UPDATE cvs SET job_snapshot = '[]' WHERE id = $1", broken.ID); err != nil {
		t.Fatal(err)
	}
	if none, err := repo.Claim(ctx); err == nil || none != nil {
		t.Fatalf("a CV with unreadable snapshots is not handed out: %v %v", none, err)
	}
	if cv, _ := repo.Get(ctx, someone, broken.ID); cv.Status != models.StatusFailed {
		t.Fatalf("it is failed, so the queue moves on: %+v", cv)
	}
	if none, err := repo.Claim(ctx); err != nil || none != nil {
		t.Fatalf("and never claimed again: %v %v", none, err)
	}
	if err := repo.Checking(ctx, first.ID, &models.Preview{From: "a", To: "b"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.Recover(ctx, repositories.StaleAfter); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{first.ID, second.ID} {
		if cv, _ := repo.Get(ctx, me, id); cv.Status == models.StatusQueued {
			t.Fatalf("a CV a live worker is writing stays its own: %+v", cv)
		}
	}
	if err := repo.Recover(ctx, 0); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{first.ID, second.ID} {
		if cv, _ := repo.Get(ctx, me, id); cv.Status != models.StatusQueued {
			t.Fatalf("recovered to queued: %+v", cv)
		}
	}

	claimed, _ = repo.Claim(ctx)
	if err := repo.Checking(ctx, claimed.ID, &models.Preview{From: "from", To: "to"}); err != nil {
		t.Fatal(err)
	}
	if cv, _ := repo.Get(ctx, me, claimed.ID); cv.Status != models.StatusChecking || cv.Preview.To != "to" {
		t.Fatalf("checking: %+v", cv)
	}
	written := models.Written{Highlights: []string{"SQL"}, Tailored: models.CvDocument{Summary: "Tailored."}, Ats: models.Ats{Passed: 1, Total: 2}}
	until := time.Date(2026, 11, 25, 18, 0, 0, 0, time.UTC)
	by := models.Authorship{WrittenBy: "claude", Model: "claude-sonnet-5-5", Refused: 2, RulesReason: "", LimitUntil: &until}
	if err := repo.Complete(ctx, claimed.ID, written, by); err != nil {
		t.Fatal(err)
	}
	ready, _ := repo.Get(ctx, me, claimed.ID)
	if ready.Status != models.StatusReady || ready.Tailored.Summary != "Tailored." || ready.Ats.Total != 2 || ready.Highlights[0] != "SQL" || ready.Profile == nil ||
		*ready.WrittenBy != "claude" || ready.Model != "claude-sonnet-5-5" || ready.Refused != 2 || !ready.LimitUntil.Equal(until) {
		t.Fatalf("ready: %+v", ready)
	}
	if ready.EditedAt != nil {
		t.Fatal("a CV as written was not edited")
	}
	edited, err := repo.SaveTailored(ctx, me, claimed.ID, models.CvDocument{Summary: "My own words."}, models.Ats{Passed: 2, Total: 2})
	if err != nil || edited == nil || edited.Tailored.Summary != "My own words." || edited.Ats.Passed != 2 || edited.EditedAt == nil ||
		edited.Highlights[0] != "SQL" || edited.Profile == nil {
		t.Fatalf("edited: %+v %v", edited, err)
	}
	if other, err := repo.SaveTailored(ctx, identity.New(uuid.New(), uuid.NewString()), claimed.ID, models.CvDocument{}, models.Ats{}); err != nil || other != nil {
		t.Fatalf("another person cannot edit it: %+v %v", other, err)
	}
	if source, err := repo.Source(ctx, me, claimed.ID); err != nil || source == nil || source.ID != claimed.ID {
		t.Fatalf("source: %+v %v", source, err)
	}

	if err := repo.Complete(ctx, claimed.ID, models.Written{}, models.Authorship{WrittenBy: "rules"}); !errors.Is(err, repositories.ErrNotWriting) {
		t.Fatalf("a late worker is told the CV is no longer its own: %v", err)
	}
	for _, err := range []error{repo.Checking(ctx, claimed.ID, nil), repo.Touch(ctx, claimed.ID), repo.Release(ctx, claimed.ID),
		repo.Fail(ctx, uuid.New())} {
		if !errors.Is(err, repositories.ErrNotWriting) {
			t.Fatalf("a change that touches no CV: %v", err)
		}
	}
	if again, _ := repo.Get(ctx, me, claimed.ID); again.Tailored.Summary != "My own words." {
		t.Fatalf("a late worker does not overwrite a CV it no longer holds: %+v", again)
	}

	failing, _ := repo.Claim(ctx)
	if err := repo.Fail(ctx, failing.ID); err != nil {
		t.Fatal(err)
	}
	if cv, _ := repo.Get(ctx, me, failing.ID); cv.Status != models.StatusFailed {
		t.Fatalf("failed: %+v", cv)
	}
}

func TestQueueRecoversOnlyCVsWhoseWorkerStoppedTouchingThem(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgCvRepository(pool)
	me := identity.New(uuid.New(), uuid.NewString())
	alive, dead := newCv(t, repo, me), newCv(t, repo, me)
	for range 2 {
		if claimed, err := repo.Claim(ctx); err != nil || claimed == nil {
			t.Fatalf("claim: %v %v", claimed, err)
		}
	}
	stale := repositories.StaleAfter + time.Minute
	if _, err := pool.Exec(ctx, "UPDATE cvs SET updated_at = NOW() - make_interval(secs => $1)", stale.Seconds()); err != nil {
		t.Fatal(err)
	}
	if err := repo.Touch(ctx, alive.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.Recover(ctx, repositories.StaleAfter); err != nil {
		t.Fatal(err)
	}
	if cv, _ := repo.Get(ctx, me, alive.ID); cv.Status != models.StatusWriting {
		t.Fatalf("a CV its worker touches stays its own: %+v", cv)
	}
	if cv, _ := repo.Get(ctx, me, dead.ID); cv.Status != models.StatusQueued {
		t.Fatalf("a CV nobody touched for StaleAfter is queued again: %+v", cv)
	}
}

func TestCvSummariesLeaveOutWhatWasWritten(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgCvRepository(pool)
	me, other := identity.New(uuid.New(), uuid.NewString()), identity.New(uuid.New(), uuid.NewString())
	first := newCv(t, repo, me)
	claimed, _ := repo.Claim(ctx)
	if err := repo.Complete(ctx, claimed.ID, models.Written{Tailored: models.CvDocument{Summary: "Tailored."}}, models.Authorship{WrittenBy: "rules"}); err != nil {
		t.Fatal(err)
	}
	second, err := createCv(repo, me, uuid.MustParse(jobID), "ro")
	if err != nil {
		t.Fatal(err)
	}
	items, err := repo.Summaries(ctx, me, nil)
	if err != nil || len(items) != 2 || items[0].ID != second.ID || items[1].ID != first.ID {
		t.Fatalf("newest first: %+v %v", items, err)
	}
	full, _ := repo.Get(ctx, me, first.ID)
	equal := items[1].Status == models.StatusReady && items[1].JobTitle == full.JobTitle && items[1].Company == full.Company &&
		items[1].JobID == full.JobID && items[1].CreatedAt.Equal(full.CreatedAt) && items[1].UpdatedAt.Equal(full.UpdatedAt)
	if !equal {
		t.Fatalf("a summary has the CV's fields: %+v %+v", items[1], full)
	}
	unknown := uuid.New()
	if items, err := repo.Summaries(ctx, me, &unknown); err != nil || len(items) != 0 {
		t.Fatalf("another job: %+v %v", items, err)
	}
	if items, err := repo.Summaries(ctx, other, nil); err != nil || len(items) != 0 {
		t.Fatalf("another person's: %+v %v", items, err)
	}
}

func TestQueueGivesUpAfterMaxAttempts(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgCvRepository(pool)
	me := identity.New(uuid.New(), uuid.NewString())
	cv := newCv(t, repo, me)
	for attempt := 1; attempt <= repositories.MaxAttempts; attempt++ {
		if claimed, err := repo.Claim(ctx); err != nil || claimed == nil {
			t.Fatalf("attempt %d: %v %v", attempt, claimed, err)
		}
		if err := repo.Release(ctx, cv.ID); err != nil {
			t.Fatal(err)
		}
	}
	if found, _ := repo.Get(ctx, me, cv.ID); found.Status != models.StatusFailed {
		t.Fatalf("given up: %+v", found)
	}
}

func TestQueueFailuresSurface(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	repo := repositories.NewPgCvRepository(pool)
	pool.Close()
	ctx := context.Background()
	if _, err := repo.Claim(ctx); err == nil {
		t.Fatal("claim on a closed pool")
	}
	if err := repo.Fail(ctx, uuid.New()); err == nil {
		t.Fatal("fail on a closed pool")
	}
	if _, err := repo.Create(ctx, identity.Dev(), repositories.NewCv{}); err == nil {
		t.Fatal("create on a closed pool")
	}
}

func TestServiceWritesACvThroughTheWorker(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	cfg := config.Defaults()
	service := app.BuildWith(&cfg, pool, newSeedSources(t), writer.New(nil), nil)
	status, cv := testutil.Do(t, service.Handler, http.MethodPost, "/api/v1/cvs", map[string]any{"job_id": jobID, "confirmed": []int{0}})
	if status != http.StatusAccepted || cv["status"] != "queued" {
		t.Fatalf("queued: %d %v", status, cv)
	}
	if !service.Worker.Next(context.Background()) {
		t.Fatal("the worker writes it")
	}
	status, ready := testutil.Do(t, service.Handler, http.MethodGet, "/api/v1/cvs/"+cv["id"].(string), nil)
	ats, _ := ready["ats"].(map[string]any)
	tailored, _ := ready["tailored"].(map[string]any)
	preview, _ := ready["preview"].(map[string]any)
	if status != http.StatusOK || ready["status"] != "ready" || ats["total"] != float64(14) || tailored["name"] != "Andrei Popescu" ||
		preview["from"] != "Built and maintained deployment pipelines for internal services." {
		t.Fatalf("ready: %d %v", status, ready)
	}
	if status, questions := testutil.Do(t, service.Handler, http.MethodGet, "/api/v1/jobs/"+jobID+"/questions", nil); status != http.StatusOK ||
		questions["base_score"] == nil {
		t.Fatalf("questions: %d %v", status, questions)
	}
}

func TestJobAnalysesAreKeptPerJob(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgCvRepository(pool)
	job := uuid.New()
	if raw, err := repo.Analysis(ctx, job); err != nil || raw != nil {
		t.Fatalf("no analysis yet: %s %v", raw, err)
	}
	for _, role := range []string{"first", "second"} {
		if err := repo.SaveAnalysis(ctx, job, json.RawMessage(`{"role":"`+role+`"}`), "claude-sonnet-5-5"); err != nil {
			t.Fatal(err)
		}
	}
	if raw, err := repo.Analysis(ctx, job); err != nil || string(raw) != `{"role": "second"}` {
		t.Fatalf("the latest analysis: %s %v", raw, err)
	}
	pool.Close()
	if _, err := repo.Analysis(ctx, job); err == nil {
		t.Fatal("a closed pool fails")
	}
}

func TestProbesAreKeptPerPersonAndJob(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgCvRepository(pool).WithScope(bindTenant(pool))
	me := identity.New(uuid.New(), uuid.NewString())
	other := identity.New(uuid.New(), uuid.NewString())
	job := uuid.New()
	if probe, err := repo.Probe(ctx, me, job); err != nil || probe != nil {
		t.Fatalf("none yet: %+v %v", probe, err)
	}
	if err := repo.SaveProbe(ctx, me, job, repositories.StoredProbe{Fingerprint: "a", Status: models.ProbePending}); err != nil {
		t.Fatal(err)
	}
	questions := []models.ProbeQuestion{{Theme: "CI/CD", Question: "How many?", Place: "other"}}
	if err := repo.SaveProbe(ctx, me, job, repositories.StoredProbe{Fingerprint: "a", Status: models.ProbeReady, Questions: questions}); err != nil {
		t.Fatal(err)
	}
	probe, err := repo.Probe(ctx, me, job)
	if err != nil || probe.Status != models.ProbeReady || probe.Fingerprint != "a" || probe.Questions[0].Question != "How many?" || probe.UpdatedAt.IsZero() {
		t.Fatalf("kept: %+v %v", probe, err)
	}
	if probe, err := repo.Probe(ctx, other, job); err != nil || probe != nil {
		t.Fatalf("another person's: %+v %v", probe, err)
	}
}

func TestLettersAreKeptPerCvAndOwner(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgCvRepository(pool).WithScope(bindTenant(pool))
	me := identity.New(uuid.New(), uuid.NewString())
	other := identity.New(uuid.New(), uuid.NewString())
	cv := newCv(t, repo, me)
	if letter, err := repo.Letter(ctx, me, cv.ID); err != nil || letter != nil {
		t.Fatalf("none yet: %+v %v", letter, err)
	}
	if err := repo.SaveLetter(ctx, me, cv.ID, models.Letter{Status: models.LetterWriting, Recruiter: "Ana Pop"}); err != nil {
		t.Fatal(err)
	}
	texts := &models.LetterTexts{CoverLetter: "Dear Ana Pop,", Message: models.Message{Subject: "Application", Body: "Hi Ana,"}}
	if err := repo.SaveLetter(ctx, me, cv.ID, models.Letter{Status: models.LetterReady, Recruiter: "Ana Pop", Texts: texts, Model: "m", Refused: 1}); err != nil {
		t.Fatal(err)
	}
	letter, err := repo.Letter(ctx, me, cv.ID)
	if err != nil || letter.Status != models.LetterReady || letter.Texts.CoverLetter != "Dear Ana Pop," || letter.Texts.Message.Subject != "Application" ||
		letter.Refused != 1 || letter.Model != "m" || letter.UpdatedAt.IsZero() {
		t.Fatalf("kept: %+v %v", letter, err)
	}
	if err := repo.SaveLetter(ctx, other, cv.ID, models.Letter{Status: models.LetterFailed}); err != nil {
		t.Fatal(err)
	}
	if letter, err := repo.Letter(ctx, other, cv.ID); err != nil || letter != nil {
		t.Fatalf("another person's: %+v %v", letter, err)
	}
	task, err := repo.Source(ctx, me, cv.ID)
	if err != nil || task.ID != cv.ID || task.Job.Title == "" || task.Profile.Name == "" || task.Request.Confirmed[0] != 1 {
		t.Fatalf("source: %+v %v", task, err)
	}
	if task, err := repo.Source(ctx, other, cv.ID); err != nil || task != nil {
		t.Fatalf("another person's source: %+v %v", task, err)
	}
	if _, err := repo.Delete(ctx, me, cv.ID); err != nil {
		t.Fatal(err)
	}
	if letter, err := repo.Letter(ctx, me, cv.ID); err != nil || letter != nil {
		t.Fatalf("goes with its CV: %+v %v", letter, err)
	}
}
