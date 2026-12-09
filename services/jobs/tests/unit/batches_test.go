package unit_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"jobs/internal/apperrors"
	"jobs/internal/data/repositories"
	"jobs/internal/fetch"
	"jobs/internal/identity"
	"jobs/internal/models"
	"jobs/internal/routes"
	"jobs/internal/services"
	"jobs/tests/testutil"
)

const batchPath = jobsPath + "/batch"

// memoryBatches is an in-memory BatchRepository over memoryJobs: one batch per tenant.
type memoryBatches struct {
	mu      sync.Mutex
	jobs    *memoryJobs
	batches map[uuid.UUID]*storedBatch
	fail    map[string]error
}

type storedBatch struct {
	owner identity.IdentityContext
	batch models.Batch
}

func newMemoryBatches(jobs *memoryJobs) *memoryBatches {
	return &memoryBatches{jobs: jobs, batches: map[uuid.UUID]*storedBatch{}, fail: map[string]error{}}
}

func (m *memoryBatches) failing(method string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.fail[method]
}

func (m *memoryBatches) Start(_ context.Context, ident identity.IdentityContext, urls []string) (*models.Batch, error) {
	if err := m.failing("Start"); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if stored, ok := m.batches[ident.TenantID]; ok {
		stored.batch.Tally()
		if stored.batch.Status == models.BatchRunning {
			return nil, repositories.ErrBatchRunning
		}
	}
	batch := models.Batch{ID: uuid.New(), CreatedAt: time.Now(), Links: []models.BatchLink{}}
	for i, link := range urls {
		batch.Links = append(batch.Links, models.BatchLink{Position: i, URL: link, Status: models.LinkQueued})
	}
	m.batches[ident.TenantID] = &storedBatch{owner: ident, batch: batch}
	copied := m.copyOf(batch)
	return &copied, nil
}

func (m *memoryBatches) copyOf(batch models.Batch) models.Batch {
	batch.Links = slices.Clone(batch.Links)
	batch.Tally()
	return batch
}

func (m *memoryBatches) Latest(_ context.Context, ident identity.IdentityContext) (*models.Batch, error) {
	if err := m.failing("Latest"); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	stored, ok := m.batches[ident.TenantID]
	if !ok {
		return nil, nil
	}
	copied := m.copyOf(stored.batch)
	return &copied, nil
}

func (m *memoryBatches) Clear(_ context.Context, ident identity.IdentityContext) error {
	if err := m.failing("Clear"); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.batches, ident.TenantID)
	return nil
}

func (m *memoryBatches) link(ident identity.IdentityContext, batchID uuid.UUID, position int) *models.BatchLink {
	stored, ok := m.batches[ident.TenantID]
	if !ok || stored.batch.ID != batchID || position >= len(stored.batch.Links) {
		return nil
	}
	return &stored.batch.Links[position]
}

func (m *memoryBatches) Next(_ context.Context, ident identity.IdentityContext, batchID uuid.UUID) (*models.BatchLink, error) {
	if err := m.failing("Next"); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	stored, ok := m.batches[ident.TenantID]
	if !ok || stored.batch.ID != batchID {
		return nil, nil
	}
	for i := range stored.batch.Links {
		if stored.batch.Links[i].Status == models.LinkQueued {
			stored.batch.Links[i].Status = models.LinkReading
			link := stored.batch.Links[i]
			return &link, nil
		}
	}
	return nil, nil
}

func (m *memoryBatches) Reading(_ context.Context, ident identity.IdentityContext, batchID uuid.UUID, position int) (bool, error) {
	if err := m.failing("Reading"); err != nil {
		return false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	link := m.link(ident, batchID, position)
	return link != nil && link.Status == models.LinkReading, nil
}

func (m *memoryBatches) Finish(_ context.Context, ident identity.IdentityContext, batchID uuid.UUID, outcome models.BatchLink) error {
	if err := m.failing("Finish"); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if link := m.link(ident, batchID, outcome.Position); link != nil && link.Status == models.LinkReading {
		*link = outcome
		stored := m.batches[ident.TenantID]
		if stored.batch.Tally(); stored.batch.Status == models.BatchDone {
			now := time.Now()
			stored.batch.FinishedAt = &now
		}
	}
	return nil
}

func (m *memoryBatches) KnownJob(ctx context.Context, ident identity.IdentityContext, key string) (*uuid.UUID, error) {
	if err := m.failing("KnownJob"); err != nil {
		return nil, err
	}
	cards, _ := m.jobs.List(ctx, ident, models.JobFilter{})
	for _, card := range cards {
		if card.URL != "" && services.LinkKey(card.URL) == key {
			return &card.ID, nil
		}
	}
	return nil, nil
}

func (m *memoryBatches) Recover(context.Context) ([]repositories.UnfinishedBatch, error) {
	if err := m.failing("Recover"); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	unfinished := []repositories.UnfinishedBatch{}
	for _, stored := range m.batches {
		queued := false
		for i := range stored.batch.Links {
			if stored.batch.Links[i].Status == models.LinkReading {
				stored.batch.Links[i].Status = models.LinkQueued
			}
			queued = queued || stored.batch.Links[i].Status == models.LinkQueued
		}
		if queued {
			unfinished = append(unfinished, repositories.UnfinishedBatch{Owner: stored.owner, ID: stored.batch.ID})
		}
	}
	return unfinished, nil
}

// linkReader answers each link by its last path segment: "ok-..." reads a job, "untitled" reads no title, a fetch
// reason fails with it, "boom" fails otherwise. With a gate, each read waits for it (or for its context) and counts the
// reads under way.
type linkReader struct {
	mu       sync.Mutex
	gate     chan struct{}
	reading  map[uuid.UUID]int
	total    int
	most     map[uuid.UUID]int
	mostAll  int
	order    []string
	started  chan string
	onRead   func(ctx context.Context, link string)
	finished int
}

func newLinkReader(gated bool) *linkReader {
	r := &linkReader{reading: map[uuid.UUID]int{}, most: map[uuid.UUID]int{}, started: make(chan string, 200)}
	if gated {
		r.gate = make(chan struct{})
	}
	return r
}

func (r *linkReader) Read(ctx context.Context, link string) (*fetch.Page, error) {
	ident, _ := identity.FromContext(ctx)
	r.mu.Lock()
	r.reading[ident.TenantID]++
	r.total++
	r.most[ident.TenantID] = max(r.most[ident.TenantID], r.reading[ident.TenantID])
	r.mostAll = max(r.mostAll, r.total)
	r.order = append(r.order, link)
	onRead := r.onRead
	r.mu.Unlock()
	r.started <- link
	defer func() {
		r.mu.Lock()
		r.reading[ident.TenantID]--
		r.total--
		r.finished++
		r.mu.Unlock()
	}()
	if r.gate != nil {
		select {
		case <-r.gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if onRead != nil {
		onRead(ctx, link)
	}
	name := link[strings.LastIndex(link, "/")+1:]
	switch {
	case strings.HasPrefix(name, "ok"):
		return &fetch.Page{ReadFrom: "page_text", Title: "Platform Engineer " + name, Company: "Northwind",
			Text: "Platform Engineer\nWe run Go services on Kubernetes.\nRequirements\n- Go\n- Docker"}, nil
	case name == "untitled":
		return &fetch.Page{ReadFrom: "page_text", Text: ""}, nil
	case name == "boom":
		return nil, errors.New("connection reset")
	}
	return nil, &fetch.Error{Reason: fetch.Reason(name)}
}

type batchHarness struct {
	jobs    *memoryJobs
	repo    *memoryBatches
	reader  *linkReader
	service *services.BatchService
}

func newBatchHarness(gated bool) *batchHarness {
	jobs := newMemoryJobs()
	repo := newMemoryBatches(jobs)
	reader := newLinkReader(gated)
	return &batchHarness{jobs: jobs, repo: repo, reader: reader,
		service: services.NewBatchService(repo, services.NewJobService(jobs, reader))}
}

func (h *batchHarness) handler(ident *identity.IdentityContext) http.Handler {
	router := chi.NewRouter()
	routes.Register(router, routes.Deps{DB: okPinger{}, Jobs: services.NewJobService(h.jobs, h.reader), Batches: h.service})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ident != nil {
			r = r.WithContext(identity.WithContext(r.Context(), *ident))
		}
		router.ServeHTTP(w, r)
	})
}

// waitReads waits until n reads have started.
func (h *batchHarness) waitReads(t *testing.T, n int) {
	t.Helper()
	for range n {
		select {
		case <-h.reader.started:
		case <-time.After(5 * time.Second):
			t.Fatalf("fewer than %d reads started", n)
		}
	}
}

func links(urls ...string) map[string]any {
	return map[string]any{"urls": urls}
}

func linkStatuses(body map[string]any) []string {
	out := []string{}
	for _, raw := range body["links"].([]any) {
		link := raw.(map[string]any)
		entry := fmt.Sprint(link["position"], " ", link["status"])
		if link["reason"] != nil {
			entry += " " + link["reason"].(string)
		}
		out = append(out, entry)
	}
	return out
}

func TestCleanLinks(t *testing.T) {
	got, err := services.CleanLinks([]string{" https://jobs.example.com/a ", "", "https://jobs.example.com/a/", "  ",
		"https://jobs.example.com/a#apply", "http://jobs.example.com/b"})
	if err != nil || !slices.Equal(got, []string{"https://jobs.example.com/a", "http://jobs.example.com/b"}) {
		t.Fatalf("trimmed, blanks and repeats dropped: %q %v", got, err)
	}
	many := []string{}
	for i := range services.MaxBatchLinks {
		many = append(many, fmt.Sprintf("https://jobs.example.com/%d", i), fmt.Sprintf("https://jobs.example.com/%d/", i))
	}
	if got, err := services.CleanLinks(many); err != nil || len(got) != services.MaxBatchLinks {
		t.Fatalf("50 links, each twice: %d %v", len(got), err)
	}
	for name, tc := range map[string]struct {
		urls  []string
		index any
	}{
		"none":        {nil, nil},
		"blank only":  {[]string{" ", ""}, nil},
		"too many":    {append(many, "https://jobs.example.com/51"), nil},
		"not a link":  {[]string{"https://jobs.example.com/a", "", "jobs.example.com/b"}, 2},
		"ftp":         {[]string{"ftp://jobs.example.com/a"}, 0},
		"too long":    {[]string{"https://jobs.example.com/" + strings.Repeat("a", 2000)}, 0},
		"inner space": {[]string{"https://jobs.example.com/a", "https://jobs.example.com/a b"}, 1},
	} {
		_, err := services.CleanLinks(tc.urls)
		var invalid *apperrors.Error
		if !errors.As(err, &invalid) || invalid.Code != apperrors.ValidationFailed || invalid.Context["field"] != "urls" ||
			invalid.Context["index"] != tc.index {
			t.Errorf("%s: %+v", name, err)
		}
	}
}

func TestBatchReadsEveryLinkThroughRoutes(t *testing.T) {
	h := newBatchHarness(false)
	dev := identity.Dev()
	handler := h.handler(&dev)
	known, err := h.jobs.Create(context.Background(), dev, models.JobInput{Title: "Known", URL: "https://jobs.example.com/ok-known/",
		Source: "link", ReadFrom: "page_text"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if status, body := testutil.Do(t, handler, http.MethodGet, batchPath, nil); status != http.StatusNotFound || testutil.ErrorCode(body) != "NOT_FOUND" {
		t.Fatalf("no batch yet: %d %v", status, body)
	}
	urls := []string{"https://jobs.example.com/ok-one", "https://jobs.example.com/ok-known#apply", "https://jobs.example.com/login_required",
		"https://jobs.example.com/no_job_data", "https://jobs.example.com/fetch_failed", "https://jobs.example.com/too_large",
		"https://jobs.example.com/blocked_address", "https://jobs.example.com/untitled", "https://jobs.example.com/boom"}
	status, started := testutil.Do(t, handler, http.MethodPost, batchPath, links(urls...))
	if status != http.StatusAccepted || started["status"] != "running" || started["finished_at"] != nil ||
		len(started["links"].([]any)) != len(urls) || started["links"].([]any)[1].(map[string]any)["url"] != urls[1] {
		t.Fatalf("started: %d %v", status, started)
	}
	h.service.Wait()
	status, batch := testutil.Do(t, handler, http.MethodGet, batchPath, nil)
	want := []string{"0 added", "1 exists", "2 failed login_required", "3 failed no_job_data", "4 failed fetch_failed",
		"5 failed too_large", "6 failed blocked_address", "7 failed no_job_data", "8 failed fetch_failed"}
	if status != http.StatusOK || batch["status"] != "done" || batch["finished_at"] == nil || batch["id"] != started["id"] ||
		!slices.Equal(linkStatuses(batch), want) {
		t.Fatalf("done: %d %v", status, batch)
	}
	counts := batch["counts"].(map[string]any)
	if counts["added"] != 1.0 || counts["exists"] != 1.0 || counts["failed"] != 7.0 || counts["queued"] != 0.0 || counts["reading"] != 0.0 {
		t.Fatalf("counts: %v", counts)
	}
	rows := batch["links"].([]any)
	if rows[1].(map[string]any)["job_id"] != known.ID.String() {
		t.Fatalf("a link already among the jobs points to it: %v", rows[1])
	}
	addedID := rows[0].(map[string]any)["job_id"].(string)
	added, err := h.jobs.Get(context.Background(), dev, uuid.MustParse(addedID))
	if err != nil || added == nil || added.Title != "Platform Engineer ok-one" || added.Source != "link" || added.URL != urls[0] ||
		!added.AddedByMe || added.ReadFrom != "page_text" {
		t.Fatalf("the job is added as POST /jobs adds it: %+v %v", added, err)
	}
	if slices.Contains(h.reader.order, urls[1]) {
		t.Fatal("a link already among the jobs is not read")
	}

	status, again := testutil.Do(t, handler, http.MethodPost, batchPath, links("https://jobs.example.com/ok-one/", "https://jobs.example.com/ok-two"))
	if status != http.StatusAccepted || again["id"] == started["id"] {
		t.Fatalf("a new batch replaces the finished one: %d %v", status, again)
	}
	h.service.Wait()
	if _, latest := testutil.Do(t, handler, http.MethodGet, batchPath, nil); !slices.Equal(linkStatuses(latest), []string{"0 exists", "1 added"}) {
		t.Fatalf("the job added by the last batch exists now: %v", latest)
	}
	if status, _ := testutil.Do(t, handler, http.MethodDelete, batchPath, nil); status != http.StatusNoContent {
		t.Fatalf("clear: %d", status)
	}
	if status, _ := testutil.Do(t, handler, http.MethodGet, batchPath, nil); status != http.StatusNotFound {
		t.Fatalf("cleared: %d", status)
	}
	if status, _ := testutil.Do(t, handler, http.MethodDelete, batchPath, nil); status != http.StatusNoContent {
		t.Fatalf("clearing nothing: %d", status)
	}
}

func TestBatchRequestsThroughRoutes(t *testing.T) {
	h := newBatchHarness(true)
	dev := identity.Dev()
	handler := h.handler(&dev)
	for name, tc := range map[string]struct {
		payload any
		index   any
	}{
		"empty":      {links(), nil},
		"blank":      {links(" "), nil},
		"bad link":   {links("https://jobs.example.com/ok", "mailto:hr@example.com"), 1.0},
		"wrong type": {map[string]any{"urls": "https://jobs.example.com/ok"}, nil},
		"not json":   {"{", nil},
	} {
		status, body := testutil.Do(t, handler, http.MethodPost, batchPath, tc.payload)
		if status != http.StatusUnprocessableEntity || testutil.ErrorCode(body) != "VALIDATION_FAILED" || errorContext(body, "index") != tc.index {
			t.Errorf("%s: %d %v", name, status, body)
		}
	}
	if _, body := testutil.Do(t, handler, http.MethodPost, batchPath, links("ftp://x")); errorContext(body, "field") != "urls" {
		t.Errorf("the field is urls: %v", body)
	}
	if status, _ := testutil.Do(t, handler, http.MethodPost, batchPath, links("https://jobs.example.com/ok-a")); status != http.StatusAccepted {
		t.Fatalf("started: %d", status)
	}
	h.waitReads(t, 1)
	status, body := testutil.Do(t, handler, http.MethodPost, batchPath, links("https://jobs.example.com/ok-b"))
	if status != http.StatusConflict || testutil.ErrorCode(body) != "CONSTRAINT_VIOLATION" || errorContext(body, "reason") != "batch_running" {
		t.Fatalf("one batch at a time: %d %v", status, body)
	}
	close(h.reader.gate)
	h.service.Wait()

	anonymous := h.handler(nil)
	for _, method := range []string{http.MethodPost, http.MethodGet, http.MethodDelete} {
		if status, body := testutil.Do(t, anonymous, method, batchPath, links("https://jobs.example.com/ok")); status != http.StatusUnauthorized {
			t.Errorf("%s without identity: %d %v", method, status, body)
		}
	}
	down := apperrors.New(apperrors.DatabaseUnavailable, "down")
	for method, failing := range map[string]string{http.MethodPost: "Start", http.MethodGet: "Latest", http.MethodDelete: "Clear"} {
		h.repo.fail[failing] = down
		if status, _ := testutil.Do(t, handler, method, batchPath, links("https://jobs.example.com/ok")); status != http.StatusServiceUnavailable {
			t.Errorf("%s with the database down: %d", method, status)
		}
	}
	plain := chi.NewRouter()
	routes.Register(plain, routes.Deps{DB: okPinger{}, Jobs: services.NewJobService(h.jobs, h.reader)})
	if status, _ := testutil.Do(t, plain, http.MethodGet, batchPath, nil); status != http.StatusNotFound {
		t.Errorf("no batch service: %d", status)
	}
}

func TestBatchReadsTwoLinksPerPersonAndFourInAll(t *testing.T) {
	h := newBatchHarness(true)
	people := []identity.IdentityContext{}
	for i := range 3 {
		person := identity.New(uuid.New(), fmt.Sprint("person-", i))
		people = append(people, person)
		urls := []string{}
		for j := range 3 {
			urls = append(urls, fmt.Sprintf("https://jobs.example.com/%d/ok-%d", i, j))
		}
		if _, err := h.service.Start(context.Background(), person, models.BatchRequest{URLs: urls}); err != nil {
			t.Fatal(err)
		}
	}
	h.waitReads(t, services.BatchReads)
	time.Sleep(50 * time.Millisecond)
	h.reader.mu.Lock()
	under := h.reader.total
	h.reader.mu.Unlock()
	if under != services.BatchReads {
		t.Fatalf("reads under way: %d", under)
	}
	close(h.reader.gate)
	h.service.Wait()
	if h.reader.mostAll != services.BatchReads || h.reader.finished != 9 {
		t.Fatalf("at most 4 reads at once: %d, %d read", h.reader.mostAll, h.reader.finished)
	}
	for _, person := range people {
		if most := h.reader.most[person.TenantID]; most > services.BatchReadsPerPerson {
			t.Errorf("%s read %d links at once", person.Subject, most)
		}
		batch, err := h.service.Latest(context.Background(), person)
		if err != nil || batch.Status != models.BatchDone || batch.Counts.Added != 3 {
			t.Errorf("%s's batch: %+v %v", person.Subject, batch, err)
		}
	}
}

func TestBatchTakesLinksInOrder(t *testing.T) {
	h := newBatchHarness(true)
	urls := []string{"https://jobs.example.com/ok-0", "https://jobs.example.com/ok-1", "https://jobs.example.com/ok-2", "https://jobs.example.com/ok-3"}
	if _, err := h.service.Start(context.Background(), identity.Dev(), models.BatchRequest{URLs: urls}); err != nil {
		t.Fatal(err)
	}
	h.waitReads(t, 2)
	h.reader.mu.Lock()
	first := slices.Clone(h.reader.order)
	h.reader.mu.Unlock()
	slices.Sort(first)
	if !slices.Equal(first, urls[:2]) {
		t.Fatalf("the first two links are read first: %q", first)
	}
	close(h.reader.gate)
	h.service.Wait()
}

func TestALinkAddedWhileReadingExists(t *testing.T) {
	h := newBatchHarness(false)
	dev := identity.Dev()
	var other *models.Job
	h.reader.onRead = func(ctx context.Context, link string) {
		other, _ = h.jobs.Create(ctx, dev, models.JobInput{Title: "Added meanwhile", URL: link + "/", Source: "link", ReadFrom: "page_text"}, nil, nil)
	}
	if _, err := h.service.Start(context.Background(), dev, models.BatchRequest{URLs: []string{"https://jobs.example.com/ok-x"}}); err != nil {
		t.Fatal(err)
	}
	h.service.Wait()
	batch, err := h.service.Latest(context.Background(), dev)
	if err != nil || batch.Links[0].Status != models.LinkExists || *batch.Links[0].JobID != other.ID {
		t.Fatalf("exists after reading: %+v %v", batch, err)
	}
}

func TestClearingABatchWhileReadingDropsTheOutcome(t *testing.T) {
	h := newBatchHarness(true)
	dev := identity.Dev()
	if _, err := h.service.Start(context.Background(), dev, models.BatchRequest{URLs: []string{"https://jobs.example.com/ok-a",
		"https://jobs.example.com/ok-b", "https://jobs.example.com/ok-c"}}); err != nil {
		t.Fatal(err)
	}
	h.waitReads(t, 2)
	if err := h.service.Clear(context.Background(), dev); err != nil {
		t.Fatal(err)
	}
	close(h.reader.gate)
	h.service.Wait()
	if h.reader.finished != 2 {
		t.Fatalf("only the links being read finish: %d", h.reader.finished)
	}
	if batch, err := h.service.Latest(context.Background(), dev); batch != nil || err == nil {
		t.Fatalf("cleared: %+v %v", batch, err)
	}
	if count, _ := h.jobs.Count(context.Background(), dev, models.JobFilter{}); count != 1 {
		t.Fatalf("a cleared batch adds no job: %d jobs", count)
	}
}

func TestARestartReadsTheLinksLeftReading(t *testing.T) {
	h := newBatchHarness(true)
	dev := identity.Dev()
	stopped, stop := context.WithCancel(context.Background())
	if err := h.service.Resume(stopped); err != nil {
		t.Fatal(err)
	}
	urls := []string{"https://jobs.example.com/ok-a", "https://jobs.example.com/ok-b", "https://jobs.example.com/ok-c"}
	if _, err := h.service.Start(context.Background(), dev, models.BatchRequest{URLs: urls}); err != nil {
		t.Fatal(err)
	}
	h.waitReads(t, 2)
	stop()
	h.service.Wait()
	left, _ := h.service.Latest(context.Background(), dev)
	if left.Counts.Reading != 2 || left.Counts.Queued != 1 || left.Status != models.BatchRunning {
		t.Fatalf("a stop leaves the links being read: %+v", left.Counts)
	}

	restarted := services.NewBatchService(h.repo, services.NewJobService(h.jobs, newLinkReader(false)))
	if err := restarted.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	restarted.Wait()
	done, err := restarted.Latest(context.Background(), dev)
	if err != nil || done.Status != models.BatchDone || done.Counts.Added != 3 || done.FinishedAt == nil {
		t.Fatalf("resumed: %+v %v", done, err)
	}
	h.repo.fail["Recover"] = errors.New("down")
	if err := restarted.Resume(context.Background()); err == nil {
		t.Fatal("a failed recovery is reported")
	}
}

func TestBatchLinksFailWhenTheStoreDoes(t *testing.T) {
	dev := identity.Dev()
	for _, method := range []string{"KnownJob", "Reading"} {
		h := newBatchHarness(false)
		h.repo.fail[method] = errors.New("down")
		if _, err := h.service.Start(context.Background(), dev, models.BatchRequest{URLs: []string{"https://jobs.example.com/ok-a"}}); err != nil {
			t.Fatal(err)
		}
		h.service.Wait()
		batch, _ := h.repo.Latest(context.Background(), dev)
		if link := batch.Links[0]; link.Status != models.LinkFailed || *link.Reason != "fetch_failed" {
			t.Errorf("%s failing: %+v", method, link)
		}
	}
	h := newBatchHarness(false)
	h.repo.jobs = newMemoryJobs()
	h.jobs.fail = errors.New("down")
	if _, err := h.service.Start(context.Background(), dev, models.BatchRequest{URLs: []string{"https://jobs.example.com/ok-b"}}); err != nil {
		t.Fatal(err)
	}
	h.service.Wait()
	if batch, _ := h.repo.Latest(context.Background(), dev); *batch.Links[0].Reason != "fetch_failed" {
		t.Errorf("a job that is not added fails the link: %+v", batch.Links[0])
	}
	for _, method := range []string{"Next", "Finish"} {
		h := newBatchHarness(false)
		h.repo.fail[method] = errors.New("down")
		if _, err := h.service.Start(context.Background(), dev, models.BatchRequest{URLs: []string{"https://jobs.example.com/ok-a"}}); err != nil {
			t.Fatal(err)
		}
		h.service.Wait()
		if batch, _ := h.repo.Latest(context.Background(), dev); batch.Status != models.BatchRunning {
			t.Errorf("%s failing leaves the link for a restart: %+v", method, batch.Links[0])
		}
	}
}
