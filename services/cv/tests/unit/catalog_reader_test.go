package unit_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"cv/internal/data/repositories"
	"cv/internal/identity"
	"cv/internal/models"
	"cv/internal/services"
	"cv/internal/upstream"
	"cv/internal/worker"
	"cv/internal/writer"
)

// fakeCatalog lists its jobs, newest first, without those marked tried.
type fakeCatalog struct {
	mu       sync.Mutex
	jobs     []models.Job
	tried    []uuid.UUID
	tenants  []uuid.UUID
	listErr  error
	triedErr error
}

func (f *fakeCatalog) Unread(ctx context.Context, limit int) ([]models.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ident, ok := identity.FromContext(ctx); ok {
		f.tenants = append(f.tenants, ident.TenantID)
	}
	if f.listErr != nil {
		return nil, f.listErr
	}
	list := []models.Job{}
	for _, job := range f.jobs {
		if !slices.Contains(f.tried, job.ID) && len(list) < limit {
			list = append(list, job)
		}
	}
	return list, nil
}

func (f *fakeCatalog) ReadTried(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.triedErr != nil {
		return f.triedErr
	}
	f.tried = append(f.tried, id)
	return nil
}

// fakeAdReader reads ads; failing turns Claude unavailable when limitHit is set, as a usage limit does.
type fakeAdReader struct {
	mu        sync.Mutex
	available bool
	err       error
	limitHit  bool
	read      []uuid.UUID
	// fromKept are the jobs whose kept analysis answers.
	fromKept map[uuid.UUID]bool
}

func (f *fakeAdReader) Available() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.available
}

func (f *fakeAdReader) ReadAd(_ context.Context, job models.Job) (models.AdReading, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.read = append(f.read, job.ID)
	if f.err != nil {
		if f.limitHit {
			f.available = false
		}
		return models.AdReading{}, f.err
	}
	if f.fromKept[job.ID] {
		return models.AdReading{FromKept: true}, nil
	}
	return models.AdReading{Kept: 4, Dropped: 1}, nil
}

type fakePeople struct {
	busy  bool
	jobID uuid.UUID
}

func (f *fakePeople) AnalysesIdle() bool             { return !f.busy }
func (f *fakePeople) Analyzing(jobID uuid.UUID) bool { return jobID == f.jobID }

// memoryReads keeps the reader's reads.
type memoryReads struct {
	mu    sync.Mutex
	reads []repositories.CatalogRead
	err   error
}

func (m *memoryReads) CatalogReadsSince(_ context.Context, since time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return 0, m.err
	}
	count := 0
	for _, read := range m.reads {
		if !read.At.Before(since) {
			count++
		}
	}
	return count, nil
}

func (m *memoryReads) RecordCatalogRead(_ context.Context, read repositories.CatalogRead) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reads = append(m.reads, read)
	return nil
}

func catalogJobs(n int) []models.Job {
	jobs := []models.Job{}
	for range n {
		jobs = append(jobs, models.Job{ID: uuid.New(), Title: "Platform Engineer"})
	}
	return jobs
}

func TestTheCatalogReaderReadsTheNewestAdsUpToTheDailyCap(t *testing.T) {
	jobs := catalogJobs(5)
	catalog, ads, reads := &fakeCatalog{jobs: jobs}, &fakeAdReader{available: true}, &memoryReads{}
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	reader := worker.NewCatalogReader(catalog, ads, &fakePeople{}, reads, 2, time.Hour).WithClock(clock)
	for reader.Next(context.Background()) {
	}
	equal(t, ads.read, []uuid.UUID{jobs[0].ID, jobs[1].ID})
	equal(t, catalog.tried, []uuid.UUID{jobs[0].ID, jobs[1].ID})
	equal(t, reads.reads[0], repositories.CatalogRead{JobID: jobs[0].ID, At: now, Outcome: "read", Kept: 4, Dropped: 1})
	equal(t, catalog.tenants[0], uuid.Nil)

	restarted := worker.NewCatalogReader(catalog, ads, &fakePeople{}, reads, 2, time.Hour).WithClock(clock)
	equal(t, restarted.Next(context.Background()), false)
	now = now.Add(worker.CatalogWindow + time.Second)
	equal(t, restarted.Next(context.Background()), true)
	equal(t, ads.read[2], jobs[2].ID)
}

func TestAdsAlreadyReadTakeNoSlotOfTheDailyCap(t *testing.T) {
	jobs := catalogJobs(4)
	ads := &fakeAdReader{available: true, fromKept: map[uuid.UUID]bool{jobs[0].ID: true, jobs[1].ID: true}}
	catalog, reads := &fakeCatalog{jobs: jobs}, &memoryReads{}
	reader := worker.NewCatalogReader(catalog, ads, &fakePeople{}, reads, 1, time.Hour)
	for reader.Next(context.Background()) {
	}
	equal(t, ads.read, []uuid.UUID{jobs[0].ID, jobs[1].ID, jobs[2].ID})
	equal(t, catalog.tried, []uuid.UUID{jobs[0].ID, jobs[1].ID, jobs[2].ID})
	equal(t, len(reads.reads), 1)
	equal(t, reads.reads[0].JobID, jobs[2].ID)

	catalog.triedErr = errors.New("down")
	ads.fromKept[jobs[3].ID] = true
	if reader.WithClock(func() time.Time { return time.Now().Add(48 * time.Hour) }).Next(context.Background()) {
		t.Fatal("a job that cannot be marked tried stops the reader")
	}
}

func TestTheCatalogReaderLeavesClaudeToPeople(t *testing.T) {
	jobs := catalogJobs(2)
	catalog, ads := &fakeCatalog{jobs: jobs}, &fakeAdReader{available: true}
	busy := worker.NewCatalogReader(catalog, ads, &fakePeople{busy: true}, &memoryReads{}, 5, time.Hour)
	equal(t, busy.Next(context.Background()), false)
	off := worker.NewCatalogReader(catalog, &fakeAdReader{}, &fakePeople{}, &memoryReads{}, 5, time.Hour)
	equal(t, off.Next(context.Background()), false)
	disabled := worker.NewCatalogReader(catalog, ads, &fakePeople{}, &memoryReads{}, 0, time.Hour)
	equal(t, disabled.Next(context.Background()), false)
	disabled.Run(context.Background())
	equal(t, len(ads.read), 0)

	reader := worker.NewCatalogReader(catalog, ads, &fakePeople{jobID: jobs[0].ID}, &memoryReads{}, 5, time.Hour)
	equal(t, reader.Next(context.Background()), true)
	equal(t, ads.read, []uuid.UUID{jobs[1].ID})
	equal(t, reader.Next(context.Background()), false)
}

func TestAFailedReadWaitsAWeekUnlessClaudeStopped(t *testing.T) {
	jobs := catalogJobs(2)
	catalog, reads := &fakeCatalog{jobs: jobs}, &memoryReads{}
	failing := &fakeAdReader{available: true, err: errors.New("unreadable")}
	reader := worker.NewCatalogReader(catalog, failing, &fakePeople{}, reads, 5, time.Hour)
	equal(t, reader.Next(context.Background()), true)
	equal(t, reads.reads[0].Outcome, "failed")
	equal(t, catalog.tried, []uuid.UUID{jobs[0].ID})

	limited := &fakeAdReader{available: true, err: errors.New("usage limit"), limitHit: true}
	reader = worker.NewCatalogReader(catalog, limited, &fakePeople{}, reads, 5, time.Hour)
	equal(t, reader.Next(context.Background()), false)
	equal(t, len(reads.reads), 1)
	equal(t, catalog.tried, []uuid.UUID{jobs[0].ID})

	loggedOut := &fakeAdReader{available: true, err: fmt.Errorf("%w: %w", writer.ErrNoAnalysis, models.ErrClaudeUnavailable)}
	reader = worker.NewCatalogReader(catalog, loggedOut, &fakePeople{}, reads, 5, time.Hour)
	equal(t, reader.Next(context.Background()), false)
	equal(t, len(reads.reads), 1)
	equal(t, catalog.tried, []uuid.UUID{jobs[0].ID})
}

func TestTheCatalogReaderStopsOnItsDependencies(t *testing.T) {
	ads := &fakeAdReader{available: true}
	listing := worker.NewCatalogReader(&fakeCatalog{listErr: errors.New("down")}, ads, &fakePeople{}, &memoryReads{}, 5, time.Hour)
	equal(t, listing.Next(context.Background()), false)
	empty := worker.NewCatalogReader(&fakeCatalog{}, ads, &fakePeople{}, &memoryReads{}, 5, time.Hour)
	equal(t, empty.Next(context.Background()), false)
	counting := worker.NewCatalogReader(&fakeCatalog{jobs: catalogJobs(1)}, ads, &fakePeople{}, &memoryReads{err: errors.New("down")}, 5, time.Hour)
	equal(t, counting.Next(context.Background()), false)
	marking := worker.NewCatalogReader(&fakeCatalog{jobs: catalogJobs(1), triedErr: errors.New("down")}, ads, &fakePeople{}, &memoryReads{}, 5, time.Hour)
	equal(t, marking.Next(context.Background()), false)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	equal(t, empty.Next(ctx), false)
}

func TestTheCatalogReaderRunsUntilStopped(t *testing.T) {
	catalog, ads := &fakeCatalog{jobs: catalogJobs(3)}, &fakeAdReader{available: true}
	reader := worker.NewCatalogReader(catalog, ads, &fakePeople{}, &memoryReads{}, 10, 5*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		reader.Run(ctx)
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		ads.mu.Lock()
		n := len(ads.read)
		ads.mu.Unlock()
		if n == 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the reader never read the three ads")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the reader did not stop")
	}
}

func TestCatalogReadsPerDayComesFromTheEnvironment(t *testing.T) {
	for value, want := range map[string]int{"": worker.DefaultCatalogReadsPerDay, "0": 0, "12": 12, "-1": worker.DefaultCatalogReadsPerDay, "x": worker.DefaultCatalogReadsPerDay} {
		t.Setenv("CATALOG_READS_PER_DAY", value)
		equal(t, worker.CatalogReadsPerDay(), want)
	}
}

func TestTheServiceSaysWhenPeopleAreHavingAdsRead(t *testing.T) {
	h := &cvHarness{repo: newMemoryCvs(), sources: newFakeSources(t), printer: &fakePrinter{}}
	prober := &fakeProber{available: true, release: make(chan struct{})}
	service := services.NewCvService(h.repo, h.sources, h.printer, func() {}).WithProbes(&memoryProbes{kept: map[string]repositories.StoredProbe{}}, prober)
	id := uuid.MustParse(jobID)
	equal(t, [2]bool{service.AnalysesIdle(), service.Analyzing(id)}, [2]bool{true, false})
	if _, err := service.Analyze(context.Background(), identity.Dev(), id); err != nil {
		t.Fatal(err)
	}
	equal(t, [2]bool{service.AnalysesIdle(), service.Analyzing(id)}, [2]bool{false, true})
	close(prober.release)
	deadline := time.Now().Add(5 * time.Second)
	for !service.AnalysesIdle() || service.Analyzing(id) {
		if time.Now().After(deadline) {
			t.Fatal("the analysis never finished")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestTheUpstreamClientListsAndMarksCatalogJobs(t *testing.T) {
	var calls []string
	status := http.StatusOK
	jobsService := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.RequestURI()+" "+r.Header.Get("Authorization"))
		switch {
		case status != http.StatusOK:
			w.WriteHeader(status)
		case r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"items":[{"id":"` + jobID + `","title":"Platform Engineer"}]}`))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer jobsService.Close()
	client := upstream.New(jobsService.URL, jobsService.URL).WithTokens(&tenantMinter{}, &tenantMinter{})
	ctx := identity.WithContext(context.Background(), identity.New(uuid.Nil, "svc-cv"))
	jobs, err := client.Unread(ctx, 5)
	if err != nil || len(jobs) != 1 || jobs[0].Title != "Platform Engineer" {
		t.Fatalf("unread: %v %v", jobs, err)
	}
	if err := client.ReadTried(ctx, jobs[0].ID); err != nil {
		t.Fatal(err)
	}
	equal(t, calls, []string{"GET /api/v1/jobs/unread?limit=5 Bearer token-" + uuid.Nil.String(),
		"PUT /api/v1/jobs/" + jobID + "/read-tried Bearer token-" + uuid.Nil.String()})
	status = http.StatusForbidden
	if _, err := client.Unread(ctx, 5); err == nil {
		t.Fatal("a refused list fails")
	}
	if err := client.ReadTried(ctx, jobs[0].ID); err == nil {
		t.Fatal("a refused mark fails")
	}
	if _, err := client.Unread(context.Background(), 5); err == nil {
		t.Fatal("no identity, no token")
	}
	if err := client.ReadTried(context.Background(), jobs[0].ID); err == nil {
		t.Fatal("no identity, no token")
	}
	jobsService.Close()
	status = http.StatusOK
	if err := client.ReadTried(ctx, jobs[0].ID); err == nil {
		t.Fatal("a service that is down fails")
	}
}
