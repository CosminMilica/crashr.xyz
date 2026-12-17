package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"cv/internal/app"
	"cv/internal/apperrors"
	"cv/internal/data/repositories"
	"cv/internal/identity"
	"cv/internal/models"
	"cv/internal/upstream"
	"cv/internal/worker"
	"cv/internal/writer"
)

// memoryQueue records what the worker does with its tasks.
type memoryQueue struct {
	mu          sync.Mutex
	tasks       []*repositories.Task
	steps       []string
	preview     *models.Preview
	written     *models.Written
	by          models.Authorship
	recovered   int
	touched     int
	olderThan   time.Duration
	claimErr    error
	checkingErr error
	// completeErrs are what Complete answers, one per call, then nil.
	completeErrs []error
	failErr      error
	drained      chan struct{}
}

func (q *memoryQueue) Claim(context.Context) (*repositories.Task, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.claimErr != nil {
		return nil, q.claimErr
	}
	if len(q.tasks) == 0 {
		if q.drained != nil {
			select {
			case q.drained <- struct{}{}:
			default:
			}
		}
		return nil, nil
	}
	task := q.tasks[0]
	q.tasks = q.tasks[1:]
	q.steps = append(q.steps, "writing")
	return task, nil
}

func (q *memoryQueue) Checking(_ context.Context, _ uuid.UUID, preview *models.Preview) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.steps = append(q.steps, "checking")
	q.preview = preview
	return q.checkingErr
}

func (q *memoryQueue) Complete(_ context.Context, _ uuid.UUID, written models.Written, by models.Authorship) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.steps = append(q.steps, "ready")
	if len(q.completeErrs) > 0 {
		err := q.completeErrs[0]
		q.completeErrs = q.completeErrs[1:]
		return err
	}
	q.written = &written
	q.by = by
	return nil
}

func (q *memoryQueue) Fail(context.Context, uuid.UUID) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.steps = append(q.steps, "failed")
	return q.failErr
}

func (q *memoryQueue) Release(context.Context, uuid.UUID) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.steps = append(q.steps, "queued")
	return nil
}

func (q *memoryQueue) Touch(context.Context, uuid.UUID) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.touched++
	return nil
}

func (q *memoryQueue) Recover(_ context.Context, olderThan time.Duration) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.recovered++
	q.olderThan = olderThan
	return q.claimErr
}

func task(t *testing.T) *repositories.Task {
	return &repositories.Task{ID: uuid.New(), Request: request(), Profile: sampleProfile(t), Job: catalogJob(t, 0),
		CreatedAt: time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC)}
}

func TestWorkerWritesAQueuedCVAsOfWhenItWasAskedFor(t *testing.T) {
	queue := &memoryQueue{tasks: []*repositories.Task{task(t)}}
	w := worker.New(queue, writer.New(nil), time.Hour)
	if !w.Next(context.Background()) {
		t.Fatal("a queued CV is written")
	}
	equal(t, queue.steps, []string{"writing", "checking", "ready"})
	equal(t, queue.preview.From, "Built and maintained deployment pipelines for internal services.")
	equal(t, queue.written.Tailored.Summary[:42], "DevOps engineer who automates infrastructu")
	equal(t, queue.by, models.Authorship{WrittenBy: "rules", RulesReason: "off"})
	if w.Next(context.Background()) {
		t.Fatal("an empty queue has nothing to write")
	}
}

func TestWorkerFailsACVItCannotWrite(t *testing.T) {
	queue := &memoryQueue{tasks: []*repositories.Task{task(t)}, checkingErr: errors.New("gone"), failErr: errors.New("still gone")}
	if !worker.New(queue, writer.New(nil), time.Hour).Next(context.Background()) {
		t.Fatal("the CV was taken")
	}
	equal(t, queue.steps, []string{"writing", "checking", "checking", "checking", "checking", "failed"})
}

func TestWorkerRetriesKeepingAWrittenCV(t *testing.T) {
	down := errors.New("down")
	queue := &memoryQueue{tasks: []*repositories.Task{task(t)}, completeErrs: []error{down, down}}
	worker.New(queue, writer.New(nil), time.Hour).Next(context.Background())
	equal(t, queue.steps, []string{"writing", "checking", "ready", "ready", "ready"})
	equal(t, queue.written != nil, true)
}

func TestWorkerDropsACVItNoLongerHolds(t *testing.T) {
	queue := &memoryQueue{tasks: []*repositories.Task{task(t)}, completeErrs: []error{repositories.ErrNotWriting}}
	if !worker.New(queue, writer.New(nil), time.Hour).Next(context.Background()) {
		t.Fatal("the CV was taken")
	}
	equal(t, queue.steps, []string{"writing", "checking", "ready"})
}

// finishingWriter writes the CV as the service stops.
type finishingWriter struct{ stop context.CancelFunc }

func (f finishingWriter) Write(context.Context, *repositories.Task) (models.Written, models.Authorship, error) {
	f.stop()
	return models.Written{}, models.Authorship{WrittenBy: models.WrittenByRules}, nil
}

func TestWorkerKeepsACVWrittenAsItStops(t *testing.T) {
	queue := &memoryQueue{tasks: []*repositories.Task{task(t)}}
	ctx, cancel := context.WithCancel(context.Background())
	worker.New(queue, finishingWriter{cancel}, time.Hour).Next(ctx)
	equal(t, queue.steps, []string{"writing", "checking", "ready"})
}

// slowWriter writes until released or its context ends.
type slowWriter struct{ release chan struct{} }

func (s slowWriter) Write(ctx context.Context, _ *repositories.Task) (models.Written, models.Authorship, error) {
	select {
	case <-s.release:
		return models.Written{}, models.Authorship{WrittenBy: models.WrittenByRules}, nil
	case <-ctx.Done():
		return models.Written{}, models.Authorship{}, ctx.Err()
	}
}

func TestWorkerTouchesTheCVWhileItWrites(t *testing.T) {
	queue := &memoryQueue{tasks: []*repositories.Task{task(t)}}
	release := make(chan struct{})
	go func() {
		time.Sleep(60 * time.Millisecond)
		close(release)
	}()
	worker.New(queue, slowWriter{release}, time.Hour).WithHeartbeat(5 * time.Millisecond).Next(context.Background())
	queue.mu.Lock()
	touched := queue.touched
	queue.mu.Unlock()
	if touched < 2 {
		t.Fatalf("a long write is touched every heartbeat: %d", touched)
	}
	time.Sleep(20 * time.Millisecond)
	queue.mu.Lock()
	defer queue.mu.Unlock()
	equal(t, queue.touched, touched)
	equal(t, queue.steps, []string{"writing", "checking", "ready"})
	equal(t, repositories.StaleAfter >= 4*repositories.HeartbeatEvery, true)
}

func TestStoppingTheServiceWaitsForTheCVToBeQueuedAgain(t *testing.T) {
	queue := &memoryQueue{tasks: []*repositories.Task{task(t)}}
	service := app.Service{Worker: worker.New(queue, slowWriter{make(chan struct{})}, time.Hour)}
	stop := service.Start(context.Background())
	for {
		queue.mu.Lock()
		writing := len(queue.steps) > 0
		queue.mu.Unlock()
		if writing {
			break
		}
		time.Sleep(time.Millisecond)
	}
	equal(t, stop(5*time.Second), true)
	queue.mu.Lock()
	equal(t, queue.steps, []string{"writing", "queued"})
	queue.mu.Unlock()

	stuck := make(chan struct{})
	defer close(stuck)
	blocked := app.Service{Worker: worker.New(&memoryQueue{tasks: []*repositories.Task{task(t)}}, ignoringWriter{stuck}, time.Hour)}
	stopBlocked := blocked.Start(context.Background())
	time.Sleep(10 * time.Millisecond)
	equal(t, stopBlocked(20*time.Millisecond), false)
}

// ignoringWriter writes until released, whatever its context says.
type ignoringWriter struct{ release chan struct{} }

func (i ignoringWriter) Write(context.Context, *repositories.Task) (models.Written, models.Authorship, error) {
	<-i.release
	return models.Written{}, models.Authorship{}, errors.New("stopped")
}

func TestWorkerStopsOnAClaimError(t *testing.T) {
	queue := &memoryQueue{claimErr: apperrors.New(apperrors.DatabaseUnavailable, "down")}
	if worker.New(queue, writer.New(nil), time.Hour).Next(context.Background()) {
		t.Fatal("nothing is written when the queue is down")
	}
}

func TestWorkerRunRecoversThenWritesWhatItIsWokenFor(t *testing.T) {
	queue := &memoryQueue{drained: make(chan struct{}, 1)}
	w := worker.New(queue, writer.New(nil), time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		w.Run(ctx)
		close(done)
	}()
	<-queue.drained
	queue.mu.Lock()
	queue.tasks = append(queue.tasks, task(t))
	queue.mu.Unlock()
	w.Wake()
	w.Wake()
	<-queue.drained
	cancel()
	<-done
	queue.mu.Lock()
	defer queue.mu.Unlock()
	equal(t, queue.recovered, 1)
	equal(t, queue.olderThan, repositories.StaleAfter)
	equal(t, queue.steps, []string{"writing", "checking", "ready"})
}

// stoppingWriter is a writer whose service stops while it writes.
type stoppingWriter struct{ stop context.CancelFunc }

func (s stoppingWriter) Write(ctx context.Context, _ *repositories.Task) (models.Written, models.Authorship, error) {
	s.stop()
	return models.Written{}, models.Authorship{}, ctx.Err()
}

func TestWorkerPutsBackTheCVItWasWritingWhenItStops(t *testing.T) {
	queue := &memoryQueue{tasks: []*repositories.Task{task(t)}}
	ctx, cancel := context.WithCancel(context.Background())
	if worker.New(queue, stoppingWriter{cancel}, time.Hour).Next(ctx) {
		t.Fatal("a stopped worker takes nothing more")
	}
	equal(t, queue.steps, []string{"writing", "queued"})
}

func TestWorkerRunPollsAndSurvivesARecoveryError(t *testing.T) {
	queue := &memoryQueue{claimErr: errors.New("down")}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	worker.New(queue, writer.New(nil), 5*time.Millisecond).Run(ctx)
	equal(t, queue.recovered, 1)
}

func TestUpstreamReadsTheProfileAndTheJob(t *testing.T) {
	job := uuid.MustParse(jobID)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/profiles/me":
			_, _ = w.Write([]byte(`{"name": "Ana", "skills": ["Go"], "work_modes": ["remote"]}`))
		case "/api/v1/jobs/" + jobID:
			_, _ = w.Write([]byte(`{"id": "` + jobID + `", "title": "Engineer", "company": "Acme", "perks": []}`))
		case "/api/v1/jobs/" + uuid.Nil.String():
			_, _ = w.Write([]byte(`{`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := upstream.New(server.URL+"/", server.URL)
	profile, raw, err := client.Profile(context.Background())
	if err != nil || profile.Name != "Ana" || string(raw) == "" {
		t.Fatalf("profile: %+v %s %v", profile, raw, err)
	}
	found, raw, err := client.Job(context.Background(), job)
	if err != nil || found.Title != "Engineer" || string(raw) == "" {
		t.Fatalf("job: %+v %v", found, err)
	}
	var appErr *apperrors.Error
	if _, _, err := client.Job(context.Background(), uuid.New()); !errors.As(err, &appErr) || appErr.Code != apperrors.NotFound {
		t.Fatalf("unknown job: %v", err)
	}
	if _, _, err := client.Job(context.Background(), uuid.Nil); !errors.As(err, &appErr) || appErr.Code != apperrors.DependencyUnavailable {
		t.Fatalf("unreadable job: %v", err)
	}
	broken := upstream.New(server.URL+"/nowhere", server.URL+"/nowhere")
	if _, _, err := broken.Profile(context.Background()); !errors.As(err, &appErr) || appErr.Code != apperrors.DependencyUnavailable {
		t.Fatalf("missing profile: %v", err)
	}
	if _, _, err := broken.Job(context.Background(), job); !errors.As(err, &appErr) || appErr.Code != apperrors.NotFound {
		t.Fatalf("missing jobs route: %v", err)
	}
}

func TestUpstreamAsksTheJobsServiceHowCloseAnAdReadsToTheRoles(t *testing.T) {
	var query string
	answer, status := `{"id": "x", "role_similarity": 0.6123}`, http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	defer server.Close()
	client := upstream.New(server.URL, server.URL)
	job := uuid.MustParse(jobID)

	got := client.RoleSimilarity(context.Background(), job, []string{"DevOps Engineer", "SRE"})
	if got == nil || *got != 0.6123 || query != "role=DevOps+Engineer&role=SRE" {
		t.Fatalf("similarity: %v, asked %q", got, query)
	}
	query = "untouched"
	if client.RoleSimilarity(context.Background(), job, nil) != nil || query != "untouched" {
		t.Fatalf("no role, no question: %q", query)
	}
	answer = `{"id": "x", "role_similarity": null}`
	if got := client.RoleSimilarity(context.Background(), job, []string{"SRE"}); got != nil {
		t.Fatalf("a job with no vector yet: %v", *got)
	}
	answer = `{`
	if got := client.RoleSimilarity(context.Background(), job, []string{"SRE"}); got != nil {
		t.Fatalf("an answer that is not JSON: %v", *got)
	}
	answer, status = `{"role_similarity": 0.9}`, http.StatusServiceUnavailable
	if got := client.RoleSimilarity(context.Background(), job, []string{"SRE"}); got != nil {
		t.Fatalf("a service that refuses: %v", *got)
	}
	server.Close()
	if got := client.RoleSimilarity(context.Background(), job, []string{"SRE"}); got != nil {
		t.Fatalf("a service that is off: %v", *got)
	}
}

func TestUpstreamReportsUnreachableAndUnreadableServices(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/profiles/me" {
			_, _ = w.Write([]byte(`[`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	var appErr *apperrors.Error
	client := upstream.New(server.URL, server.URL)
	if _, _, err := client.Profile(context.Background()); !errors.As(err, &appErr) || appErr.Code != apperrors.DependencyUnavailable {
		t.Fatalf("unreadable profile: %v", err)
	}
	if _, _, err := client.Job(context.Background(), uuid.New()); !errors.As(err, &appErr) || appErr.Context["dependency"] != "jobs" {
		t.Fatalf("failing jobs: %v", err)
	}
	server.Close()
	if _, _, err := client.Profile(context.Background()); !errors.As(err, &appErr) || appErr.Context["dependency"] != "profile" {
		t.Fatalf("unreachable profile: %v", err)
	}
	if _, _, err := upstream.New("http://bad host", "").Profile(context.Background()); err == nil {
		t.Fatal("a bad URL fails")
	}
}

func TestUpstreamFromEnv(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"name": "From env"}`))
	}))
	defer server.Close()
	t.Setenv("PROFILE_SERVICE_URL", server.URL)
	t.Setenv("JOBS_SERVICE_URL", " ")
	client, err := upstream.FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	profile, _, err := client.Profile(context.Background())
	if err != nil || profile.Name != "From env" {
		t.Fatalf("env profile: %+v %v", profile, err)
	}
}

func TestUpstreamSetsTheJobsRequirements(t *testing.T) {
	var got map[string][]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/api/v1/jobs/"+jobID+"/requirements" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	client := upstream.New(server.URL, server.URL)
	if err := client.SetRequirements(context.Background(), uuid.MustParse(jobID), []string{"Go"}, []string{"Rust"}); err != nil {
		t.Fatal(err)
	}
	equal(t, got, map[string][]string{"must_have": {"Go"}, "nice_to_have": {"Rust"}})
	if err := client.SetRequirements(context.Background(), uuid.New(), nil, nil); err == nil {
		t.Fatal("an unknown job fails")
	}
	server.Close()
	if err := client.SetRequirements(context.Background(), uuid.New(), nil, nil); err == nil {
		t.Fatal("an unreachable service fails")
	}
	if err := upstream.New("", "http://bad host").SetRequirements(context.Background(), uuid.New(), nil, nil); err == nil {
		t.Fatal("a bad URL fails")
	}
}

func TestUpstreamCallsWithServiceTokensForTheTenant(t *testing.T) {
	var minted []string
	tokens := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		minted = append(minted, r.PostForm.Get("audience")+" "+r.PostForm.Get("tenant_id"))
		_, _ = w.Write([]byte(`{"access_token": "token-for-` + r.PostForm.Get("audience") + `", "expires_in": 300}`))
	}))
	defer tokens.Close()
	var seen []string
	services := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
		if r.URL.Path == "/api/v1/profiles/me" {
			_, _ = w.Write([]byte(`{"name": "Ana"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id": "` + uuid.Nil.String() + `", "title": "Accountant"}`))
	}))
	defer services.Close()
	t.Setenv("PROFILE_SERVICE_URL", services.URL)
	t.Setenv("JOBS_SERVICE_URL", services.URL)
	t.Setenv("GATEKEEPER_CLIENT_ID", "svc-cv")
	t.Setenv("GATEKEEPER_CLIENT_SECRET", "secret")
	t.Setenv("GATEKEEPER_TOKEN_ENDPOINT", tokens.URL)
	client, err := upstream.FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	tenant := uuid.New()
	ctx := identity.WithContext(context.Background(), identity.New(tenant, "ana"))
	if profile, _, err := client.Profile(ctx); err != nil || profile.Name != "Ana" {
		t.Fatalf("profile: %+v %v", profile, err)
	}
	if _, _, err := client.Job(ctx, uuid.Nil); err != nil {
		t.Fatal(err)
	}
	if err := client.SetRequirements(ctx, uuid.Nil, []string{"SAP"}, nil); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(minted) != fmt.Sprintf("[svc-profile %s svc-jobs %s]", tenant, tenant) {
		t.Fatalf("one token per service, for the caller's tenant, kept until it expires: %v", minted)
	}
	want := []string{"GET /api/v1/profiles/me Bearer token-for-svc-profile", "GET /api/v1/jobs/" + uuid.Nil.String() + " Bearer token-for-svc-jobs",
		"PUT /api/v1/jobs/" + uuid.Nil.String() + "/requirements Bearer token-for-svc-jobs"}
	if fmt.Sprint(seen) != fmt.Sprint(want) {
		t.Fatalf("each call carries its service's token: %v", seen)
	}
	if _, _, err := client.Profile(context.Background()); err == nil {
		t.Fatal("a call without a tenant is refused before it leaves")
	}
	t.Setenv("GATEKEEPER_TOKEN_ENDPOINT", "")
	if _, err := upstream.FromEnv(); err == nil {
		t.Fatal("half the gatekeeper's credentials is a configuration error")
	}
}
