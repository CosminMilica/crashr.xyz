package integration_test

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"

	"cv/internal/app"
	"cv/internal/config"
	"cv/internal/data/repositories"
	"cv/internal/identity"
	"cv/internal/models"
	"cv/internal/writer"
	"cv/tests/testutil"
)

func TestACvWaitingForTheSameJobIsReturnedInsteadOfAnother(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgCvRepository(pool).WithScope(bindTenant(pool))
	me, other := identity.New(uuid.New(), "me"), identity.New(uuid.New(), "other")
	job := uuid.MustParse(jobID)
	first, err := createCv(repo, me, job, "en")
	if err != nil {
		t.Fatal(err)
	}
	again, err := createCv(repo, me, job, "")
	if err != nil || again.ID != first.ID || again.Status != models.StatusQueued {
		t.Fatalf("the same job and language: %+v %v", again, err)
	}
	romanian, err := createCv(repo, me, job, "ro")
	if err != nil || romanian.ID == first.ID {
		t.Fatalf("another language is another CV: %+v %v", romanian, err)
	}
	if theirs, err := createCv(repo, other, job, "en"); err != nil || theirs.ID == first.ID {
		t.Fatalf("another person's CV: %+v %v", theirs, err)
	}

	if _, err := createCv(repo, me, uuid.New(), "en"); !errors.Is(err, repositories.ErrQueueFull) {
		t.Fatalf("a third waiting CV: %v", err)
	}
	if waiting, err := createCv(repo, me, job, "en"); err != nil || waiting.ID != first.ID {
		t.Fatalf("a full queue still returns the CV waiting for the job: %+v %v", waiting, err)
	}

	claimed, err := repo.Claim(ctx)
	if err != nil || claimed.ID != first.ID {
		t.Fatalf("claim: %+v %v", claimed, err)
	}
	if writing, err := createCv(repo, me, job, "en"); err != nil || writing.ID != first.ID {
		t.Fatalf("a CV being written is returned: %+v %v", writing, err)
	}
	if err := repo.Complete(ctx, first.ID, models.Written{}, models.Authorship{WrittenBy: models.WrittenByRules}); err != nil {
		t.Fatal(err)
	}
	next, err := createCv(repo, me, job, "en")
	if err != nil || next.ID == first.ID || next.Status != models.StatusQueued {
		t.Fatalf("once ready, a new request queues a new CV: %+v %v", next, err)
	}
}

func TestOnePersonsRequestsAtOnceQueueAtMostTheLimit(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	repo := repositories.NewPgCvRepository(pool).WithScope(bindTenant(pool))
	me := identity.New(uuid.New(), "me")
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		created = map[uuid.UUID]bool{}
		full    int
	)
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cv, err := createCv(repo, me, uuid.New(), "en")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case errors.Is(err, repositories.ErrQueueFull):
				full++
			case err != nil:
				t.Error(err)
			default:
				created[cv.ID] = true
			}
		}()
	}
	wg.Wait()
	if len(created) != repositories.MaxPending || full != 6-repositories.MaxPending {
		t.Fatalf("queued %d, refused %d", len(created), full)
	}

	other := identity.New(uuid.New(), "other")
	job := uuid.New()
	ids := make(chan uuid.UUID, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cv, err := createCv(repo, other, job, "ro")
			if err != nil {
				t.Error(err)
				return
			}
			ids <- cv.ID
		}()
	}
	wg.Wait()
	close(ids)
	distinct := map[uuid.UUID]bool{}
	for id := range ids {
		distinct[id] = true
	}
	if len(distinct) != 1 {
		t.Fatalf("the same request at once queues one CV: %v", distinct)
	}
}

func TestTheWorkerTakesTurnsBetweenPeople(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgCvRepository(pool)
	ana, bob := identity.New(uuid.New(), "ana"), identity.New(uuid.New(), "bob")
	a1, a2 := newCv(t, repo, ana), newCv(t, repo, ana)
	b1 := newCv(t, repo, bob)
	claim := func(want uuid.UUID, why string) {
		t.Helper()
		claimed, err := repo.Claim(ctx)
		if err != nil || claimed == nil || claimed.ID != want {
			t.Fatalf("%s: %+v %v", why, claimed, err)
		}
	}
	claim(a1.ID, "the oldest first")
	claim(b1.ID, "not another CV of a person being written for")
	for _, id := range []uuid.UUID{a1.ID, b1.ID} {
		if err := repo.Complete(ctx, id, models.Written{}, models.Authorship{WrittenBy: models.WrittenByRules}); err != nil {
			t.Fatal(err)
		}
	}
	claim(a2.ID, "then the rest")

	cara, dan := identity.New(uuid.New(), "cara"), identity.New(uuid.New(), "dan")
	c1, c2 := newCv(t, repo, cara), newCv(t, repo, cara)
	d1 := newCv(t, repo, dan)
	if err := repo.Complete(ctx, a2.ID, models.Written{}, models.Authorship{WrittenBy: models.WrittenByRules}); err != nil {
		t.Fatal(err)
	}
	claim(c1.ID, "the oldest of people never served")
	if err := repo.Complete(ctx, c1.ID, models.Written{}, models.Authorship{WrittenBy: models.WrittenByRules}); err != nil {
		t.Fatal(err)
	}
	claim(d1.ID, "a person not served yet before an older CV of one just served")
	claim(c2.ID, "and the last")
}

func TestAFullQueueIsAConflictWithItsLimit(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	cfg := config.Defaults()
	service := app.BuildWith(&cfg, pool, newSeedSources(t), writer.New(nil), nil)
	status, first := testutil.Do(t, service.Handler, http.MethodPost, "/api/v1/cvs", map[string]any{"job_id": jobID})
	if status != http.StatusAccepted {
		t.Fatalf("queued: %d %v", status, first)
	}
	status, again := testutil.Do(t, service.Handler, http.MethodPost, "/api/v1/cvs", map[string]any{"job_id": jobID, "language": "en"})
	if status != http.StatusAccepted || again["id"] != first["id"] || again["status"] != "queued" {
		t.Fatalf("the waiting CV, as a new one would be: %d %v", status, again)
	}
	if _, err := createCv(repositories.NewPgCvRepository(pool), identity.Dev(), uuid.New(), "en"); err != nil {
		t.Fatal(err)
	}
	status, body := testutil.Do(t, service.Handler, http.MethodPost, "/api/v1/cvs", map[string]any{"job_id": jobID, "language": "ro"})
	envelope, _ := body["error"].(map[string]any)
	details, _ := envelope["context"].(map[string]any)
	if status != http.StatusConflict || testutil.ErrorCode(body) != "CONSTRAINT_VIOLATION" || details["reason"] != "cv_queue_full" ||
		details["limit"] != float64(repositories.MaxPending) {
		t.Fatalf("full: %d %v", status, body)
	}
}
