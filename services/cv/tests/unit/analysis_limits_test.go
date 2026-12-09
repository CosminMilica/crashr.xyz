package unit_test

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"cv/internal/apperrors"
	"cv/internal/identity"
	"cv/internal/models"
	"cv/internal/routes"
	"cv/internal/services"
	"cv/internal/writer"
	"cv/tests/testutil"
)

// memoryRequests is an in-memory AnalysisRequests store.
type memoryRequests struct {
	mu   sync.Mutex
	at   map[uuid.UUID][]time.Time
	fail error
}

func newMemoryRequests() *memoryRequests {
	return &memoryRequests{at: map[uuid.UUID][]time.Time{}}
}

func (m *memoryRequests) RequestAnalysis(_ context.Context, ident identity.IdentityContext, _ uuid.UUID, now time.Time, limit int,
	window time.Duration) (bool, time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return false, time.Time{}, m.fail
	}
	kept := slices.DeleteFunc(m.at[ident.TenantID], func(at time.Time) bool { return !at.After(now.Add(-window)) })
	if len(kept) >= limit {
		m.at[ident.TenantID] = kept
		return false, slices.MinFunc(kept, func(a, b time.Time) int { return a.Compare(b) }).Add(window), nil
	}
	m.at[ident.TenantID] = append(kept, now)
	return true, time.Time{}, nil
}

func (m *memoryRequests) count(person uuid.UUID) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.at[person])
}

// gatedProber holds each analysis until its job is released, and records the order they start in.
type gatedProber struct {
	*fakeProber
	mu       sync.Mutex
	gates    map[uuid.UUID]chan struct{}
	started  chan uuid.UUID
	order    []uuid.UUID
	people   map[uuid.UUID]int
	most     int
	running  int
	mostEach int
}

func newGatedProber() *gatedProber {
	return &gatedProber{fakeProber: &fakeProber{available: true}, gates: map[uuid.UUID]chan struct{}{},
		started: make(chan uuid.UUID, 100), people: map[uuid.UUID]int{}}
}

func (p *gatedProber) gate(job uuid.UUID) chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.gates[job]; !ok {
		p.gates[job] = make(chan struct{})
	}
	return p.gates[job]
}

func (p *gatedProber) Analyze(ctx context.Context, job models.Job) error {
	ident, _ := identity.FromContext(ctx)
	gate := p.gate(job.ID)
	p.mu.Lock()
	p.order = append(p.order, job.ID)
	p.running++
	p.people[ident.TenantID]++
	p.most = max(p.most, p.running)
	p.mostEach = max(p.mostEach, p.people[ident.TenantID])
	p.mu.Unlock()
	p.started <- job.ID
	<-gate
	p.mu.Lock()
	p.running--
	p.people[ident.TenantID]--
	p.mu.Unlock()
	return nil
}

func (p *gatedProber) waitStart(t *testing.T) uuid.UUID {
	t.Helper()
	select {
	case id := <-p.started:
		return id
	case <-time.After(5 * time.Second):
		t.Fatal("no analysis started")
		return uuid.Nil
	}
}

func (p *gatedProber) quiet(t *testing.T) {
	t.Helper()
	select {
	case id := <-p.started:
		t.Fatalf("an analysis started past the limits: %s", id)
	case <-time.After(50 * time.Millisecond):
	}
}

// moreJobs adds n jobs to the sources and returns their ids.
func moreJobs(t *testing.T, sources *fakeSources, n int) []uuid.UUID {
	t.Helper()
	ids := []uuid.UUID{}
	for range n {
		job := catalogJob(t, 0)
		job.ID = uuid.New()
		sources.jobs[job.ID] = job
		ids = append(ids, job.ID)
	}
	return ids
}

func TestAnalysesRunOnePerPersonAndTwoInAllInOrder(t *testing.T) {
	h := &cvHarness{repo: newMemoryCvs(), sources: newFakeSources(t), printer: &fakePrinter{}}
	prober := newGatedProber()
	store := newMemoryRequests()
	service := services.NewCvService(h.repo, h.sources, h.printer, func() {}).WithProbes(&memoryProbes{}, prober).WithAnalysisRequests(store)
	jobs := moreJobs(t, h.sources, 4)
	ana, bob, cleo := identity.New(uuid.New(), "ana"), identity.New(uuid.New(), "bob"), identity.New(uuid.New(), "cleo")
	asked := []struct {
		who identity.IdentityContext
		job uuid.UUID
	}{{ana, jobs[0]}, {ana, jobs[1]}, {bob, jobs[2]}, {cleo, jobs[3]}, {bob, jobs[1]}}
	for _, ask := range asked {
		probe, err := service.Analyze(context.Background(), ask.who, ask.job)
		if err != nil || probe.Status != models.ProbePending {
			t.Fatalf("asked: %+v %v", probe, err)
		}
	}
	if store.count(ana.TenantID) != 2 || store.count(bob.TenantID) != 1 || store.count(cleo.TenantID) != 1 {
		t.Fatal("a job already waiting is not counted again")
	}
	started := []uuid.UUID{prober.waitStart(t), prober.waitStart(t)}
	prober.quiet(t)
	slices.SortFunc(started, func(a, b uuid.UUID) int { return slices.Index(jobs, a) - slices.Index(jobs, b) })
	if !slices.Equal(started, []uuid.UUID{jobs[0], jobs[2]}) {
		t.Fatalf("ana's first and bob's start; ana's second waits: %v", started)
	}
	close(prober.gate(jobs[0]))
	if next := prober.waitStart(t); next != jobs[1] {
		t.Fatalf("ana's second goes before cleo's, asked later: %v", next)
	}
	prober.quiet(t)
	close(prober.gate(jobs[2]))
	if next := prober.waitStart(t); next != jobs[3] {
		t.Fatalf("cleo's starts when bob's ends: %v", next)
	}
	close(prober.gate(jobs[1]))
	close(prober.gate(jobs[3]))
	deadline := time.Now().Add(5 * time.Second)
	for {
		prober.mu.Lock()
		running := prober.running
		prober.mu.Unlock()
		if running == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the analyses never ended")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if prober.most != services.Analyses || prober.mostEach != services.AnalysesPerPerson {
		t.Fatalf("at once: %d in all, %d for one person", prober.most, prober.mostEach)
	}
}

func TestAnalysesAreCappedPerDay(t *testing.T) {
	h := &cvHarness{repo: newMemoryCvs(), sources: newFakeSources(t), printer: &fakePrinter{}}
	prober := &fakeProber{available: true}
	store := newMemoryRequests()
	newService := func() *services.CvService {
		return services.NewCvService(h.repo, h.sources, h.printer, func() {}).WithProbes(&memoryProbes{}, prober).WithAnalysisRequests(store)
	}
	service := newService()
	router := chi.NewRouter()
	routes.Register(router, routes.Deps{DB: okPinger{}, Cvs: service, Writer: writer.New(nil)})
	dev := identity.Dev()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		router.ServeHTTP(w, r.WithContext(identity.WithContext(r.Context(), dev)))
	})
	now := time.Now()
	oldest := now.Add(-23*time.Hour - 30*time.Minute)
	store.at[dev.TenantID] = []time.Time{now.Add(-25 * time.Hour), oldest}
	for range services.MaxAnalysesPerDay - 2 {
		store.at[dev.TenantID] = append(store.at[dev.TenantID], now.Add(-time.Hour))
	}
	jobs := moreJobs(t, h.sources, 3)

	prober.available = false
	if _, body := testutil.Do(t, handler, http.MethodPost, "/api/v1/jobs/"+jobs[0].String()+"/analysis", nil); body["status"] != "unavailable" {
		t.Fatalf("unavailable: %v", body)
	}
	prober.available = true
	h.sources.profile = models.Profile{}
	if probe, _ := service.Analyze(context.Background(), dev, jobs[0]); probe.Status != models.ProbeIncomplete {
		t.Fatalf("incomplete: %+v", probe)
	}
	h.sources.profile = sampleProfile(t)
	if store.count(dev.TenantID) != services.MaxAnalysesPerDay {
		t.Fatalf("neither is counted: %d", store.count(dev.TenantID))
	}

	status, body := testutil.Do(t, handler, http.MethodPost, "/api/v1/jobs/"+jobs[0].String()+"/analysis", nil)
	if status != http.StatusAccepted || body["status"] != "pending" || body["until"] != nil {
		t.Fatalf("the 30th: %d %v", status, body)
	}
	status, body = testutil.Do(t, handler, http.MethodPost, "/api/v1/jobs/"+jobs[1].String()+"/analysis", nil)
	if status != http.StatusAccepted || body["status"] != "limited" || body["until"] != oldest.Add(24*time.Hour).UTC().Format(time.RFC3339Nano) ||
		len(body["questions"].([]any)) != 0 {
		t.Fatalf("the 31st: %d %v", status, body)
	}
	if probe, _ := newService().Analyze(context.Background(), dev, jobs[1]); probe.Status != models.ProbeLimited || probe.Until == nil {
		t.Fatalf("a restart keeps the count: %+v", probe)
	}
	analysed := h.sources.jobs[jobs[2]]
	analysed.RequirementsFrom = "analysis"
	h.sources.jobs[jobs[2]] = analysed
	if probe, _ := service.Analyze(context.Background(), dev, jobs[2]); probe.Status != models.ProbePending {
		t.Fatalf("a job already analysed is not capped: %+v", probe)
	}
	if other, _ := service.Analyze(context.Background(), identity.New(uuid.New(), "bob"), jobs[1]); other.Status != models.ProbePending {
		t.Fatalf("another person has their own count: %+v", other)
	}

	store.fail = apperrors.New(apperrors.DatabaseUnavailable, "down")
	fresh := moreJobs(t, h.sources, 1)[0]
	if status, _ := testutil.Do(t, handler, http.MethodPost, "/api/v1/jobs/"+fresh.String()+"/analysis", nil); status != http.StatusServiceUnavailable {
		t.Fatalf("the count unreadable: %d", status)
	}
	store.fail = nil
	if probe, err := service.Analyze(context.Background(), identity.New(uuid.New(), "cleo"), fresh); err != nil || probe.Status != models.ProbePending {
		t.Fatalf("a failed count asks nothing, so the job can be asked for again: %+v %v", probe, err)
	}
}
