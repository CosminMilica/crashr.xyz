package unit_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"jobs/internal/fetch"
	"jobs/internal/importer"
	"jobs/internal/models"
)

var posturiSlugs = strings.Fields(`alba arad arges bacau bihor bistrita-nasaud botosani braila brasov bucuresti buzau calarasi
	caras-severin cluj constanta covasna dambovita dolj galati giurgiu gorj harghita hunedoara ialomita iasi ilfov maramures
	mehedinti mures neamt olt prahova salaj satu-mare sibiu suceava teleorman timis tulcea valcea vaslui vrancea`)

// flakySite answers posturi.gov.ro's list with the status in answer (an empty list page for 200), with header's
// headers, counting the requests.
func flakySite(t *testing.T) (server *httptest.Server, answer *atomic.Int32, header http.Header, hits *atomic.Int32) {
	t.Helper()
	answer, hits, header = &atomic.Int32{}, &atomic.Int32{}, http.Header{}
	answer.Store(http.StatusOK)
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		for name, values := range header {
			w.Header()[name] = values
		}
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(int(answer.Load()))
		_, _ = w.Write([]byte(posturiListPage("pg_city="+r.URL.Query().Get("pg_city"), 1, 1, 0)))
	}))
	t.Cleanup(server.Close)
	return server, answer, header, hits
}

// clockedReader reads host from base on the clock *now, recording waits instead of sleeping.
func clockedReader(base string, now *time.Time) *fetch.Reader {
	return fetch.New(fetch.Options{AllowLoopback: true, Timeout: time.Second, Hosts: map[string]string{"posturi.gov.ro": base},
		Now: func() time.Time { return *now }, Sleep: func(context.Context, time.Duration) error { return nil }})
}

func TestPosturiPausesAfterTwoFailuresUntilTheNextRun(t *testing.T) {
	server, answer, _, hits := flakySite(t)
	now := posturiNow
	reader := clockedReader(server.URL, &now)
	ctx := context.Background()
	list := func(county string) error {
		_, _, err := reader.List(ctx, "posturi-gov", county, importer.Romania)
		return err
	}

	answer.Store(http.StatusServiceUnavailable)
	if err := list("iasi"); err == nil || errors.Is(err, fetch.ErrPaused) {
		t.Fatalf("one failure: %v", err)
	}
	if err := list("cluj"); !errors.Is(err, fetch.ErrPaused) || !strings.Contains(err.Error(), "status 503") {
		t.Fatalf("a second failure in a row pauses the site: %v", err)
	}
	if err := list("timis"); !errors.Is(err, fetch.ErrPaused) || hits.Load() != 2 {
		t.Fatalf("a paused site is not called: %v %d", err, hits.Load())
	}
	reader.NewRun()
	answer.Store(http.StatusOK)
	if err := list("timis"); err != nil || hits.Load() != 3 {
		t.Fatalf("the next run calls it again: %v %d", err, hits.Load())
	}

	for _, status := range []int{http.StatusForbidden, http.StatusNotFound, http.StatusTooManyRequests} {
		answer.Store(int32(status))
		if err := list("olt"); err == nil || errors.Is(err, fetch.ErrPaused) {
			t.Fatalf("%d after a 403 and a 404 between: %v", status, err)
		}
	}
	if err := list("olt"); !errors.Is(err, fetch.ErrPaused) {
		t.Fatalf("a 429 then a 429 pause it: %v", err)
	}

	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	unreachable := clockedReader(gone.URL, &now)
	_, _, first := unreachable.List(ctx, "posturi-gov", "iasi", importer.Romania)
	_, _, second := unreachable.List(ctx, "posturi-gov", "iasi", importer.Romania)
	if first == nil || errors.Is(first, fetch.ErrPaused) || !errors.Is(second, fetch.ErrPaused) {
		t.Fatalf("connection failures count: %v / %v", first, second)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	quiet := clockedReader(gone.URL, &now)
	for range 3 {
		if _, _, err := quiet.List(cancelled, "posturi-gov", "iasi", importer.Romania); err == nil || errors.Is(err, fetch.ErrPaused) {
			t.Fatalf("a cancelled request is not the site's failure: %v", err)
		}
	}
}

func TestPosturiHonoursRetryAfter(t *testing.T) {
	server, answer, header, hits := flakySite(t)
	now := posturiNow
	reader := clockedReader(server.URL, &now)
	ctx := context.Background()
	list := func() error {
		_, _, err := reader.List(ctx, "posturi-gov", "iasi", importer.Romania)
		return err
	}

	answer.Store(http.StatusTooManyRequests)
	header.Set("Retry-After", "120")
	if err := list(); !errors.Is(err, fetch.ErrPaused) {
		t.Fatalf("a 429 with Retry-After pauses at once: %v", err)
	}
	reader.NewRun()
	if err := list(); !errors.Is(err, fetch.ErrPaused) || hits.Load() != 1 {
		t.Fatalf("a new run waits for Retry-After: %v %d", err, hits.Load())
	}
	now = now.Add(121 * time.Second)
	answer.Store(http.StatusOK)
	if err := list(); err != nil || hits.Load() != 2 {
		t.Fatalf("after Retry-After the site is called again: %v %d", err, hits.Load())
	}

	answer.Store(http.StatusServiceUnavailable)
	header.Set("Retry-After", now.Add(time.Hour).Format(http.TimeFormat))
	if err := list(); !errors.Is(err, fetch.ErrPaused) {
		t.Fatalf("a 503 with a Retry-After date: %v", err)
	}
	now = now.Add(30 * time.Minute)
	reader.NewRun()
	if err := list(); !errors.Is(err, fetch.ErrPaused) || hits.Load() != 3 {
		t.Fatalf("until the date: %v %d", err, hits.Load())
	}
	now = now.Add(31 * time.Minute)
	reader.NewRun()
	header.Set("Retry-After", "soon")
	if err := list(); err == nil || errors.Is(err, fetch.ErrPaused) || hits.Load() != 4 {
		t.Fatalf("a Retry-After that does not read is one failure: %v %d", err, hits.Load())
	}
}

// greenhouseSite answers one Greenhouse board with a DevOps job in Bucharest.
func greenhouseSite(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jobs":[{"id":7,"title":"DevOps Engineer","location":{"name":"Bucharest, Romania"},` +
			`"absolute_url":"https://job-boards.greenhouse.io/northwind/jobs/7","content":"&lt;p&gt;Kubernetes&lt;/p&gt;"}]}`))
	}))
	t.Cleanup(server.Close)
	return server
}

func TestImportStopsAPausedPlatformForTheRunAndClosesNothing(t *testing.T) {
	posturi, answer, _, hits := flakySite(t)
	answer.Store(http.StatusServiceUnavailable)
	greenhouse := greenhouseSite(t)
	now := posturiNow
	reader := fetch.New(fetch.Options{AllowLoopback: true, Hosts: map[string]string{"posturi.gov.ro": posturi.URL, "boards-api.greenhouse.io": greenhouse.URL},
		Now: func() time.Time { return now }, Sleep: func(context.Context, time.Duration) error { return nil }})
	boards := []importer.Board{}
	for _, county := range posturiSlugs[:12] {
		boards = append(boards, importer.Board{Company: "Posturi.gov.ro", Platform: "posturi-gov", Board: county})
	}
	boards = append(boards, importer.Board{Company: "Northwind", Platform: "greenhouse", Board: "northwind"})
	store := &memoryImports{jobs: map[string]models.ImportedJob{}}
	im := importer.New(store, reader, boards, nil, freeLock, time.Millisecond).
		WithClock(func() time.Time { return time.Date(2026, 11, 29, 2, 0, 0, 0, time.UTC) })

	results := im.RunOnce(context.Background())
	got := []string{}
	for _, r := range results {
		got = append(got, r.Board.Board)
	}
	same(t, got, append(slices.Clone(posturiSlugs[:12]), "northwind"))
	if errors.Is(results[0].Err, fetch.ErrPaused) || !errors.Is(results[1].Err, fetch.ErrPaused) || !errors.Is(results[2].Err, fetch.ErrPaused) ||
		!results[2].Partial || results[12].Err != nil || results[12].Kept != 1 || hits.Load() != 2 {
		t.Fatalf("results: %+v, %d requests", results, hits.Load())
	}
	same(t, store.closed, []string{"greenhouse/northwind"})
	if len(store.backfilled) != 0 || store.expired != 1 {
		t.Fatalf("no county is backfilled, and jobs past their deadline still close: %v %d", store.backfilled, store.expired)
	}
	if len(store.listed) != 1 || len(store.listed[0]) != 13 {
		t.Fatalf("the boards a run does not read stay listed: %v", store.listed)
	}

	im.RunOnce(context.Background())
	if hits.Load() != 4 {
		t.Fatalf("the next run tries the platform again: %d", hits.Load())
	}
}

func TestImporterReadsAPosturiCountyBackOnceThenTwoDays(t *testing.T) {
	boards := []importer.Board{{Company: "A", Platform: "greenhouse", Board: "a"}}
	for _, county := range posturiSlugs[:3] {
		boards = append(boards, importer.Board{Company: "Posturi.gov.ro", Platform: "posturi-gov", Board: county})
	}
	lister := &fakeLister{partial: map[string]bool{"arges": true}}
	store := &memoryImports{jobs: map[string]models.ImportedJob{}}
	im := importer.New(store, lister, boards, nil, freeLock, 0)
	im.RunOnce(context.Background())
	same(t, lister.calls, []string{"greenhouse/a@RO", "posturi-gov/alba@RO", "posturi-gov/arad@RO", "posturi-gov/arges@RO"})
	same(t, lister.days, []string{"alba:45", "arad:45", "arges:45"})
	same(t, store.backfilled, map[string]bool{"posturi-gov/alba": true, "posturi-gov/arad": true})
	if store.expired != 1 || len(store.listed[0]) != 4 {
		t.Fatalf("every run closes the jobs past their deadline, and reads every county: %d %v", store.expired, store.listed)
	}

	lister.days = nil
	im.RunOnce(context.Background())
	same(t, lister.days, []string{"alba:2", "arad:2", "arges:45"})

	store.backfillErr = errors.New("database down")
	if r := im.Import(context.Background(), boards[1]); !errors.Is(r.Err, store.backfillErr) {
		t.Fatalf("a backfill state that does not read fails the board: %+v", r)
	}
	store.backfillErr, store.expiredErr = nil, errors.New("database down")
	if results := im.RunOnce(context.Background()); len(results) != 4 || store.expired != 3 {
		t.Fatalf("a failed deadline close is logged: %+v", results)
	}
}

func TestImportStopsDescribingWhenThePlatformPauses(t *testing.T) {
	devops := func(id string) fetch.Posting {
		return fetch.Posting{ID: id, Places: []string{"Bucharest"}, Page: fetch.Page{Title: "DevOps Engineer"}, InCountry: true}
	}
	lister := &fakeLister{postings: map[string][]fetch.Posting{"a": {devops("1"), devops("2")}, "b": {devops("3")}},
		paused: map[string]bool{"1": true}}
	store := &memoryImports{jobs: map[string]models.ImportedJob{}}
	boards := []importer.Board{{Company: "A", Platform: "greenhouse", Board: "a"}, {Company: "B", Platform: "greenhouse", Board: "b"}}
	results := importer.New(store, lister, boards, nil, freeLock, time.Millisecond).RunOnce(context.Background())
	if len(results) != 2 || !results[0].Partial || !errors.Is(results[0].Err, fetch.ErrPaused) || results[0].Kept != 0 ||
		!results[1].Partial || !errors.Is(results[1].Err, fetch.ErrPaused) {
		t.Fatalf("results: %+v", results)
	}
	same(t, lister.described, []string{"1"})
	same(t, lister.calls, []string{"greenhouse/a@RO"})
	if len(store.closed) != 0 || len(store.jobs) != 0 {
		t.Fatalf("a paused board closes nothing: %v %v", store.closed, store.jobs)
	}
}

// A request waiting for its turn at a guarded site neither waits for the request before it to answer nor outlives its
// context.
func TestGuardedSiteWaitsOutsideTheLockAndHonoursTheContext(t *testing.T) {
	release, arrived := make(chan struct{}), make(chan struct{}, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		<-release
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(posturiListPage("pg_city="+r.URL.Query().Get("pg_city"), 1, 1, 0)))
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	reader := fetch.New(fetch.Options{AllowLoopback: true, Timeout: 10 * time.Second, Hosts: map[string]string{"posturi.gov.ro": server.URL}})

	go func() { _, _, _ = reader.List(context.Background(), "posturi-gov", "iasi", importer.Romania) }()
	<-arrived
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, _, err := reader.List(ctx, "posturi-gov", "cluj", importer.Romania)
	if err == nil || errors.Is(err, fetch.ErrPaused) || time.Since(start) > 2*time.Second {
		t.Fatalf("a request waiting its turn ends with its context: %v after %v", err, time.Since(start))
	}
}
