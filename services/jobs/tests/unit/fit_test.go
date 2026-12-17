package unit_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"jobs/internal/data/repositories"
	"jobs/internal/fit"
	"jobs/internal/identity"
	"jobs/internal/routes"
	"jobs/internal/services"
	"jobs/tests/testutil"
)

// fakeEmbedder turns a text into [1 0] when it names devops, [1 1] for backend and [0 1] otherwise, and records its calls.
type fakeEmbedder struct {
	mu      sync.Mutex
	calls   [][]string
	tenants []string
	err     error
	short   bool
	hold    chan struct{}
}

func (f *fakeEmbedder) EmbedFor(_ context.Context, tenantID string, texts []string) ([][]float32, error) {
	if f.hold != nil {
		<-f.hold
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, texts)
	f.tenants = append(f.tenants, tenantID)
	if f.err != nil {
		return nil, f.err
	}
	vectors := make([][]float32, len(texts))
	for i, text := range texts {
		switch lower := strings.ToLower(text); {
		case strings.Contains(lower, "devops"):
			vectors[i] = []float32{1, 0}
		case strings.Contains(lower, "backend"):
			vectors[i] = []float32{1, 1}
		default:
			vectors[i] = []float32{0, 1}
		}
	}
	if f.short {
		return vectors[:len(vectors)-1], nil
	}
	return vectors, nil
}

// callSizes are how many texts each call embedded, smallest first: roles and ads are embedded side by side.
func (f *fakeEmbedder) callSizes() []int {
	f.mu.Lock()
	defer f.mu.Unlock()
	sizes := make([]int, len(f.calls))
	for i, call := range f.calls {
		sizes[i] = len(call)
	}
	slices.Sort(sizes)
	return sizes
}

func (f *fakeEmbedder) embedded(text string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.ContainsFunc(f.calls, func(call []string) bool { return slices.Contains(call, text) })
}

type fakeEmbeddings struct {
	mu          sync.Mutex
	ads         map[uuid.UUID]repositories.Ad
	vectors     map[uuid.UUID][]float32
	vectorsErr  error
	adsErr      error
	saveErr     error
	saved       int
	savedModels []string
	roles       map[string][]float32
	rolesErr    error
	// afterVectors runs once, after the first read of the vectors: another run saving its work in between.
	afterVectors func()
}

func newFakeEmbeddings(ads ...repositories.Ad) *fakeEmbeddings {
	f := &fakeEmbeddings{ads: map[uuid.UUID]repositories.Ad{}, vectors: map[uuid.UUID][]float32{}, roles: map[string][]float32{}}
	for _, ad := range ads {
		f.ads[ad.ID] = ad
	}
	return f
}

func (f *fakeEmbeddings) Vectors(_ context.Context, _ identity.IdentityContext, ids []uuid.UUID, _ string) (map[uuid.UUID][]float32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.vectorsErr != nil {
		return nil, f.vectorsErr
	}
	out := map[uuid.UUID][]float32{}
	for _, id := range ids {
		if vector, ok := f.vectors[id]; ok {
			out[id] = vector
		}
	}
	if hook := f.afterVectors; hook != nil {
		f.afterVectors = nil
		hook()
	}
	return out, nil
}

func (f *fakeEmbeddings) Ads(_ context.Context, _ identity.IdentityContext, ids []uuid.UUID) ([]repositories.Ad, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.adsErr != nil {
		return nil, f.adsErr
	}
	var ads []repositories.Ad
	for _, id := range ids {
		if ad, ok := f.ads[id]; ok {
			ads = append(ads, ad)
		}
	}
	return ads, nil
}

func (f *fakeEmbeddings) Save(_ context.Context, _ identity.IdentityContext, rows []repositories.Embedding) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.saveErr != nil {
		return f.saveErr
	}
	for _, row := range rows {
		f.vectors[row.JobID] = row.Vector
		f.saved++
		f.savedModels = append(f.savedModels, row.Model)
	}
	return nil
}

func (f *fakeEmbeddings) RoleVectors(_ context.Context, ident identity.IdentityContext, roles []string, model string) (map[string][]float32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rolesErr != nil {
		return nil, f.rolesErr
	}
	out := map[string][]float32{}
	for _, role := range roles {
		if vector, ok := f.roles[ident.TenantID.String()+"/"+model+"/"+role]; ok {
			out[role] = vector
		}
	}
	return out, nil
}

func (f *fakeEmbeddings) SaveRoles(_ context.Context, ident identity.IdentityContext, model string, vectors map[string][]float32) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rolesErr != nil {
		return f.rolesErr
	}
	for role, vector := range vectors {
		f.roles[ident.TenantID.String()+"/"+model+"/"+role] = vector
	}
	return nil
}

func adNamed(title string) repositories.Ad { return repositories.Ad{ID: uuid.New(), Title: title} }

func idsOf(ads ...repositories.Ad) []uuid.UUID {
	ids := make([]uuid.UUID, len(ads))
	for i, ad := range ads {
		ids[i] = ad.ID
	}
	return ids
}

func TestFitAdTextIsTheTextTheVectorsWereMeasuredWith(t *testing.T) {
	ad := repositories.Ad{Title: "Senior Python Developer", MustHave: []string{"Python", "Flask", "Django", "Git"},
		NiceToHave: []string{"Linux", "Docker", "Kubernetes", "MongoDB", "C++"},
		Responsibilities: []string{"Develop functionalities according to defined acceptance criteria;", "Write reusable, testable, and efficient code;",
			"Take part in all application development lifecycle phases;", "Review the test cases written by testers, in order to valid"}}
	equal(t, fit.AdText(ad), "Senior Python Developer. Requirements: Python, Flask, Django, Git, Linux, Docker, Kubernetes, MongoDB, C++. "+
		"Responsibilities: Develop functionalities according to defined acceptance criteria; Write reusable, testable, and efficient code; "+
		"Take part in all application development lifecycle phases; Review the test cases written by testers, in order to valid")
	equal(t, fit.AdText(repositories.Ad{Title: "Empty"}), "Empty. Requirements: . Responsibilities: ")

	many := repositories.Ad{Title: "T", Responsibilities: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}}
	equal(t, fit.AdText(many), "T. Requirements: . Responsibilities: 1 2 3 4 5 6 7 8")
	// The caller's slices are not touched by joining the requirements.
	must := make([]string, 1, 10)
	must[0] = "Go"
	fit.AdText(repositories.Ad{MustHave: must, NiceToHave: []string{"Rust"}})
	equal(t, must[:2], []string{"Go", ""})

	long := fit.AdText(repositories.Ad{Title: strings.Repeat("é", 5000)})
	if len(long) > fit.MaxText || !utf8.ValidString(long) {
		t.Errorf("an ad is cut at %d bytes on a character: %d bytes, valid %v", fit.MaxText, len(long), utf8.ValidString(long))
	}
}

func TestFitCleansTheRoles(t *testing.T) {
	equal(t, fit.CleanRoles([]string{" DevOps Engineer ", "", "SRE", "DevOps Engineer", strings.Repeat("x", fit.MaxRole+1), "  "}), []string{"DevOps Engineer", "SRE"})
	many := make([]string, 20)
	for i := range many {
		many[i] = strings.Repeat("r", i+1)
	}
	equal(t, len(fit.CleanRoles(many)), fit.MaxRoles)
	equal(t, len(fit.CleanRoles(nil)), 0)
}

func TestFitCosine(t *testing.T) {
	equal(t, fit.Cosine([]float32{1, 0}, []float32{1, 0}), 1.0)
	equal(t, fit.Cosine([]float32{1, 0}, []float32{0, 1}), 0.0)
	equal(t, fit.Cosine([]float32{1, 0}, []float32{-1, 0}), -1.0)
	equal(t, fit.Cosine([]float32{1, 0}, []float32{1, 0, 0}), 0.0)
	equal(t, fit.Cosine(nil, nil), 0.0)
	equal(t, fit.Cosine([]float32{0, 0}, []float32{1, 1}), 0.0)
	equal(t, fit.Cosine([]float32{1, 0}, []float32{0, 0}), 0.0)
}

func TestFitSimilaritiesEmbedNewAdsInTheBackgroundAndRemember(t *testing.T) {
	devops, backend, accountant := adNamed("DevOps Engineer"), adNamed("Backend Developer"), adNamed("Accountant")
	store, embedder := newFakeEmbeddings(devops, backend, accountant), &fakeEmbedder{}
	service := fit.New(embedder, store)
	ana := identity.New(uuid.New(), "ana")
	ids := idsOf(devops, backend, accountant)

	// The first request has no vectors: it answers none at once, and embeds the role and the ads in the background.
	if got := service.Similarities(context.Background(), ana, []string{"DevOps Engineer"}, ids); len(got) != 0 {
		t.Fatalf("no vectors yet: %v", got)
	}
	service.Wait()
	equal(t, embedder.callSizes(), []int{1, 3})
	equal(t, embedder.tenants, []string{ana.TenantID.String(), ana.TenantID.String()})
	equal(t, store.saved, 3)
	equal(t, store.savedModels, []string{"bge-m3", "bge-m3", "bge-m3"})

	// The next has them, and the role is remembered.
	got := service.Similarities(context.Background(), ana, []string{" DevOps Engineer "}, ids)
	equal(t, got, map[uuid.UUID]float64{devops.ID: 1, backend.ID: 0.7071, accountant.ID: 0})
	equal(t, embedder.callSizes(), []int{1, 3})

	// A new role is embedded alone, in the background; then the closest of several roles counts.
	if got = service.Similarities(context.Background(), ana, []string{"DevOps Engineer", "Accountant"}, ids); got != nil {
		t.Fatalf("a role not embedded yet: %v", got)
	}
	service.Wait()
	got = service.Similarities(context.Background(), ana, []string{"DevOps Engineer", "Accountant"}, ids)
	equal(t, got[accountant.ID], 1.0)
	equal(t, embedder.callSizes(), []int{1, 1, 3})
}

// While the embedder does not answer, a request waits for nothing: it answers none at once, and the embedder is left
// alone for RetryAfter after it failed.
func TestFitNeverWaitsForTheEmbedderAndRestsItAfterAFailure(t *testing.T) {
	ad := adNamed("DevOps Engineer")
	ana := identity.New(uuid.New(), "ana")
	slow := &fakeEmbedder{hold: make(chan struct{}), err: errors.New("unreachable")}
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	var clock sync.Mutex
	service := fit.New(slow, newFakeEmbeddings(ad)).WithClock(func() time.Time { clock.Lock(); defer clock.Unlock(); return now })
	start := time.Now()
	for range 3 {
		if got := service.Similarities(context.Background(), ana, []string{"SRE"}, []uuid.UUID{ad.ID}); got != nil {
			t.Fatalf("no role vector: %v", got)
		}
	}
	if time.Since(start) > time.Second {
		t.Fatalf("a request waited for the embedder: %v", time.Since(start))
	}
	close(slow.hold)
	service.Wait()
	// The role and the ad once each, however many requests asked meanwhile.
	equal(t, slow.callSizes(), []int{1, 1})

	service.Similarities(context.Background(), ana, []string{"SRE"}, []uuid.UUID{ad.ID})
	service.Wait()
	equal(t, slow.callSizes(), []int{1, 1})

	clock.Lock()
	now = now.Add(fit.RetryAfter + time.Second)
	clock.Unlock()
	slow.mu.Lock()
	slow.err = nil
	slow.mu.Unlock()
	service.Similarities(context.Background(), ana, []string{"SRE"}, []uuid.UUID{ad.ID})
	service.Wait()
	equal(t, slow.callSizes(), []int{1, 1, 1, 1})
	if got := service.Similarities(context.Background(), ana, []string{"SRE"}, []uuid.UUID{ad.ID}); len(got) != 1 {
		t.Fatalf("after the rest the roles and the ad are embedded: %v", got)
	}
}

func TestFitEmbedsNoAdAnotherRunEmbeddedSinceTheRequestRead(t *testing.T) {
	devops, accountant := adNamed("DevOps Engineer"), adNamed("Accountant")
	store, embedder := newFakeEmbeddings(devops, accountant), &fakeEmbedder{}
	store.afterVectors = func() { store.vectors[devops.ID] = []float32{1, 0} }
	service := fit.New(embedder, store)
	ana := identity.New(uuid.New(), "ana")

	service.Similarities(context.Background(), ana, []string{"DevOps Engineer"}, idsOf(devops, accountant))
	service.Wait()
	equal(t, embedder.callSizes(), []int{1, 1})
	equal(t, embedder.embedded(fit.AdText(accountant)), true)
	equal(t, embedder.embedded(fit.AdText(devops)), false)
	equal(t, store.saved, 1)

	// Every ad embedded meanwhile: the run asks the embedder nothing.
	other := adNamed("Backend Developer")
	store, embedder = newFakeEmbeddings(other), &fakeEmbedder{}
	store.afterVectors = func() { store.vectors[other.ID] = []float32{1, 1} }
	service = fit.New(embedder, store)
	service.Similarities(context.Background(), ana, []string{"Backend"}, idsOf(other))
	service.Wait()
	equal(t, embedder.callSizes(), []int{1})
	equal(t, store.saved, 0)

	// Vectors that cannot be read again leave the ads for a later request.
	store, embedder = newFakeEmbeddings(other), &fakeEmbedder{}
	store.afterVectors = func() { store.vectorsErr = errors.New("db down") }
	service = fit.New(embedder, store)
	service.Similarities(context.Background(), ana, []string{"Backend"}, idsOf(other))
	service.Wait()
	equal(t, embedder.callSizes(), []int{1})
	equal(t, store.saved, 0)
}

func TestFitEmbedsInBatchesAndEachJobOnceForEveryone(t *testing.T) {
	var ads []repositories.Ad
	for range 40 {
		ads = append(ads, adNamed("Backend Developer"))
	}
	store, embedder := newFakeEmbeddings(ads...), &fakeEmbedder{}
	service := fit.New(embedder, store)
	ana := identity.New(uuid.New(), "ana")
	service.Similarities(context.Background(), ana, []string{"Backend"}, idsOf(ads...))
	service.Wait()
	equal(t, embedder.callSizes(), []int{1, 8, 16, 16})

	// While a job is being embedded, a request of anyone starts nothing for it; a job no one embeds yet starts alone.
	slow := &fakeEmbedder{hold: make(chan struct{})}
	catalog, extra := []repositories.Ad{adNamed("A"), adNamed("B")}, adNamed("C")
	bea := identity.New(uuid.New(), "bea")
	store = newFakeEmbeddings(append(catalog, extra)...)
	for _, who := range []identity.IdentityContext{ana, bea} {
		store.roles[who.TenantID.String()+"/"+fit.Model+"/X"] = []float32{0, 1}
	}
	service = fit.New(slow, store)
	service.Similarities(context.Background(), ana, []string{"X"}, idsOf(catalog...))
	service.Similarities(context.Background(), bea, []string{"X"}, idsOf(catalog...))
	service.Similarities(context.Background(), bea, []string{"X"}, idsOf(append(catalog, extra)...))
	close(slow.hold)
	service.Wait()
	equal(t, slow.callSizes(), []int{1, 2})
	slow.mu.Lock()
	defer slow.mu.Unlock()
	for i, call := range slow.calls {
		want := ana.TenantID.String()
		if len(call) == 1 {
			want = bea.TenantID.String()
		}
		equal(t, slow.tenants[i], want)
	}
}

// A person's added job is embedded for that person, under their tenant.
func TestFitEmbedsAnAddedJobForItsOwner(t *testing.T) {
	mine := adNamed("DevOps Engineer")
	mine.Mine = true
	store, embedder := newFakeEmbeddings(mine), &fakeEmbedder{}
	ana := identity.New(uuid.New(), "ana")
	store.roles[ana.TenantID.String()+"/"+fit.Model+"/SRE"] = []float32{1, 0}
	service := fit.New(embedder, store)
	service.Similarities(context.Background(), ana, []string{"SRE"}, idsOf(mine))
	service.Wait()
	equal(t, embedder.tenants, []string{ana.TenantID.String()})
	equal(t, store.saved, 1)
}

func TestFitSaysNothingWhenItCannotRead(t *testing.T) {
	ad := adNamed("DevOps Engineer")
	ana := identity.New(uuid.New(), "ana")
	ids := []uuid.UUID{ad.ID}

	service := fit.New(&fakeEmbedder{}, newFakeEmbeddings(ad))
	if got := service.Similarities(context.Background(), ana, nil, ids); got != nil {
		t.Errorf("no roles: %v", got)
	}
	if got := service.Similarities(context.Background(), ana, []string{"SRE"}, nil); got != nil {
		t.Errorf("no jobs: %v", got)
	}

	down := &fakeEmbedder{err: errors.New("the model is off")}
	off := fit.New(down, newFakeEmbeddings(ad))
	if got := off.Similarities(context.Background(), ana, []string{"SRE"}, ids); got != nil {
		t.Errorf("an embedder that is off, for the roles: %v", got)
	}
	off.Wait()
	equal(t, down.callSizes(), []int{1, 1})

	short := &fakeEmbedder{short: true}
	cut := fit.New(short, newFakeEmbeddings(ad))
	cut.Similarities(context.Background(), ana, []string{"SRE", "QA"}, ids)
	cut.Wait()
	if got := cut.Similarities(context.Background(), ana, []string{"SRE", "QA"}, ids); got != nil {
		t.Errorf("fewer vectors than roles: %v", got)
	}

	broken := newFakeEmbeddings(ad)
	broken.vectorsErr = errors.New("database down")
	if got := fit.New(&fakeEmbedder{}, broken).Similarities(context.Background(), ana, []string{"SRE"}, ids); got != nil {
		t.Errorf("a store that cannot read: %v", got)
	}
}

func TestFitBackgroundWorkThatFailsLeavesNothingAndTriesAgain(t *testing.T) {
	ad := adNamed("DevOps Engineer")
	ana := identity.New(uuid.New(), "ana")
	ids := []uuid.UUID{ad.ID}
	for name, mutate := range map[string]func(*fakeEmbeddings, *fakeEmbedder){
		"ads unreadable": func(s *fakeEmbeddings, _ *fakeEmbedder) { s.adsErr = errors.New("no") },
		"save refused":   func(s *fakeEmbeddings, _ *fakeEmbedder) { s.saveErr = errors.New("no") },
		"no ad to embed": func(s *fakeEmbeddings, _ *fakeEmbedder) { s.ads = map[uuid.UUID]repositories.Ad{} },
	} {
		store, embedder := newFakeEmbeddings(ad), &fakeEmbedder{}
		mutate(store, embedder)
		service := fit.New(embedder, store)
		service.Similarities(context.Background(), ana, []string{"SRE"}, ids)
		service.Wait()
		if len(store.vectors) != 0 {
			t.Errorf("%s: kept %v", name, store.vectors)
		}
		// The tenant is free again: a request after the failure starts the work once more.
		service.Similarities(context.Background(), ana, []string{"SRE"}, ids)
		service.Wait()
	}

	store, embedder := newFakeEmbeddings(ad), &fakeEmbedder{err: errors.New("the model went off")}
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	service := fit.New(embedder, store).WithClock(func() time.Time { return now })
	service.Similarities(context.Background(), ana, []string{"SRE"}, ids)
	service.Wait()
	equal(t, len(store.vectors), 0)
	embedder.err = nil
	now = now.Add(fit.RetryAfter)
	service.Similarities(context.Background(), ana, []string{"SRE"}, ids)
	service.Wait()
	equal(t, len(store.vectors), 1)

	short := &fakeEmbedder{short: true}
	store = newFakeEmbeddings(ad, adNamed("Other"))
	service = fit.New(short, store)
	service.Similarities(context.Background(), ana, []string{"SRE"}, []uuid.UUID{ad.ID})
	service.Wait()
	equal(t, len(store.vectors), 0)
}

type fakeFitter struct {
	roles [][]string
	ids   [][]uuid.UUID
	out   map[uuid.UUID]float64
}

func (f *fakeFitter) Similarities(_ context.Context, _ identity.IdentityContext, roles []string, ids []uuid.UUID) map[uuid.UUID]float64 {
	f.roles = append(f.roles, roles)
	f.ids = append(f.ids, ids)
	return f.out
}

func fitHandler(repo *memoryJobs, fitter services.Fitter) http.Handler {
	router := chi.NewRouter()
	jobs := services.NewJobService(repo, &fakeReader{})
	if fitter != nil {
		jobs.WithFit(fitter)
	}
	routes.Register(router, routes.Deps{DB: okPinger{}, Jobs: jobs})
	dev := identity.Dev()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		router.ServeHTTP(w, r.WithContext(identity.WithContext(r.Context(), dev)))
	})
}

func TestJobsCarryTheSimilarityToTheRolesTheRequestNames(t *testing.T) {
	repo := newMemoryJobs()
	id := repo.jobs[0].ID
	fitter := &fakeFitter{out: map[uuid.UUID]float64{id: 0.6123}}
	handler := fitHandler(repo, fitter)

	status, list := testutil.Do(t, handler, http.MethodGet, jobsPath+"?role=DevOps+Engineer&role=SRE", nil)
	items, _ := list["items"].([]any)
	if status != http.StatusOK || len(items) != 1 || items[0].(map[string]any)["role_similarity"] != 0.6123 {
		t.Fatalf("list: %d %v", status, list)
	}
	equal(t, fitter.roles[0], []string{"DevOps Engineer", "SRE"})
	equal(t, fitter.ids[0], []uuid.UUID{id})

	status, one := testutil.Do(t, handler, http.MethodGet, jobsPath+"/"+id.String()+"?role=SRE", nil)
	if status != http.StatusOK || one["role_similarity"] != 0.6123 {
		t.Fatalf("get: %d %v", status, one)
	}
	equal(t, fitter.roles[1], []string{"SRE"})

	// No role named: the fitter is not asked, and the field is null.
	asked := len(fitter.roles)
	for _, path := range []string{jobsPath, jobsPath + "/" + id.String()} {
		status, body := testutil.Do(t, handler, http.MethodGet, path, nil)
		if status != http.StatusOK {
			t.Fatalf("%s: %d", path, status)
		}
		if first, ok := body["items"].([]any); ok {
			body = first[0].(map[string]any)
		}
		if value, present := body["role_similarity"]; !present || value != nil {
			t.Errorf("%s: role_similarity %v", path, value)
		}
	}
	equal(t, len(fitter.roles), asked)

	// A job the fitter has no vector for yet, and a service with no fitter at all: null.
	fitter.out = map[uuid.UUID]float64{}
	if _, list := testutil.Do(t, handler, http.MethodGet, jobsPath+"?role=SRE", nil); list["items"].([]any)[0].(map[string]any)["role_similarity"] != nil {
		t.Errorf("no vector yet: %v", list)
	}
	if _, one := testutil.Do(t, fitHandler(repo, nil), http.MethodGet, jobsPath+"/"+id.String()+"?role=SRE", nil); one["role_similarity"] != nil {
		t.Errorf("no fitter: %v", one)
	}
	if status, _ := testutil.Do(t, handler, http.MethodGet, jobsPath+"/"+uuid.NewString()+"?role=SRE", nil); status != http.StatusNotFound {
		t.Errorf("an unknown job: %d", status)
	}
}

// A role embedded once is kept, so a restarted service still says how close the ads read while the model is down, and
// a store that cannot keep it only costs embedding the role again.
func TestFitKeepsTheRolesVectorsAcrossRestarts(t *testing.T) {
	devops, backend := adNamed("DevOps Engineer"), adNamed("Backend Developer")
	ids := idsOf(devops, backend)
	store, embedder := newFakeEmbeddings(devops, backend), &fakeEmbedder{}
	ana := identity.New(uuid.New(), "ana")
	first := fit.New(embedder, store)
	first.Similarities(context.Background(), ana, []string{"DevOps Engineer"}, ids)
	first.Wait()
	want := first.Similarities(context.Background(), ana, []string{"DevOps Engineer"}, ids)
	equal(t, len(want), 2)

	down := &fakeEmbedder{err: errors.New("the model is off")}
	restarted := fit.New(down, store)
	equal(t, restarted.Similarities(context.Background(), ana, []string{"DevOps Engineer"}, ids), want)
	equal(t, down.callSizes(), []int{})

	bea := identity.New(uuid.New(), "bea")
	if got := fit.New(down, store).Similarities(context.Background(), bea, []string{"DevOps Engineer"}, ids); got != nil {
		t.Errorf("another person's kept roles are not theirs: %v", got)
	}

	forgetful := newFakeEmbeddings(devops, backend)
	forgetful.rolesErr = errors.New("database down")
	again := &fakeEmbedder{}
	service := fit.New(again, forgetful)
	service.Similarities(context.Background(), ana, []string{"DevOps Engineer"}, ids)
	service.Wait()
	equal(t, again.callSizes()[0], 1)
}
