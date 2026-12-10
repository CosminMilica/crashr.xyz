package unit_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"jobs/internal/data/repositories"
	"jobs/internal/fetch"
	"jobs/internal/importer"
	"jobs/internal/models"
)

func TestWorkdaySitesShareOnePausedGuard(t *testing.T) {
	answer, hits := &atomic.Int32{}, &atomic.Int32{}
	answer.Store(http.StatusTooManyRequests)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(int(answer.Load()))
		_, _ = w.Write([]byte(`{"total":0,"jobPostings":[],"facets":[]}`))
	}))
	t.Cleanup(server.Close)
	hosts := map[string]string{}
	for _, tenant := range []string{"a", "b", "c"} {
		hosts[tenant+".wd3.myworkdayjobs.com"] = server.URL
	}
	waits := []time.Duration{}
	now := posturiNow
	reader := fetch.New(fetch.Options{AllowLoopback: true, Hosts: hosts, WorkdayPause: 2 * time.Second, Now: func() time.Time { return now },
		Sleep: func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }})
	list := func(tenant string) error {
		_, _, err := reader.List(context.Background(), "workday", tenant+".wd3.myworkdayjobs.com/Careers", importer.Romania)
		return err
	}

	if err := list("a"); err == nil || errors.Is(err, fetch.ErrPaused) {
		t.Fatalf("one 429: %v", err)
	}
	if err := list("b"); !errors.Is(err, fetch.ErrPaused) || !strings.Contains(err.Error(), "status 429") {
		t.Fatalf("a second 429 on another site pauses Workday: %v", err)
	}
	if err := list("c"); !errors.Is(err, fetch.ErrPaused) || hits.Load() != 2 {
		t.Fatalf("a paused Workday is not called: %v %d", err, hits.Load())
	}
	if len(waits) != 1 || waits[0] < 2*time.Second {
		t.Fatalf("the second request waits WorkdayPause after the first: %v", waits)
	}
	reader.NewRun()
	answer.Store(http.StatusOK)
	if err := list("c"); err != nil || hits.Load() != 3 {
		t.Fatalf("the next run calls Workday again: %v %d", err, hits.Load())
	}
}

func TestRunReadsTheBoardsLastSeenLongestAgoFirst(t *testing.T) {
	boards := []importer.Board{{Platform: "workday", Board: "fresh"}, {Platform: "workday", Board: "stale"},
		{Platform: "greenhouse", Board: "new"}, {Platform: "workday", Board: "older"}}
	lister := &fakeLister{}
	store := &memoryImports{jobs: map[string]models.ImportedJob{}, lastSeen: map[repositories.BoardKey]time.Time{
		{Platform: "workday", Board: "fresh"}: posturiNow, {Platform: "workday", Board: "stale"}: posturiNow.AddDate(0, 0, -9),
		{Platform: "workday", Board: "older"}: posturiNow.AddDate(0, 0, -2),
	}}
	im := importer.New(store, lister, boards, nil, freeLock, 0)
	im.RunOnce(context.Background())
	same(t, lister.calls, []string{"greenhouse/new@RO", "workday/stale@RO", "workday/older@RO", "workday/fresh@RO"})

	lister.calls, store.lastSeenErr = nil, errors.New("database down")
	im.RunOnce(context.Background())
	same(t, lister.calls, []string{"workday/fresh@RO", "workday/stale@RO", "greenhouse/new@RO", "workday/older@RO"})
}

func TestPublicJobReadsTheLongerOfItsAnnouncementAndItsPage(t *testing.T) {
	announcement := "Anunț\nCondiții specifice:\n- studii superioare economice\n- cunoștințe de operare Microsoft Excel\n- experiență în contabilitate"
	posting := fetch.Posting{ID: "60400", URL: "https://posturi.gov.ro/joburi/economist-2/", InCountry: true,
		Page: fetch.Page{Title: "Economist IA", Text: "1 post economist IA, compartiment financiar-contabil", Announcement: announcement}}
	board := importer.Board{Company: "Posturi.gov.ro", Platform: "posturi-gov", Board: "bucuresti"}
	job, ok := importer.Job(board, posting)
	if !ok || !strings.Contains(strings.Join(append(job.MustHave, job.NiceToHave...), ","), "Excel") || job.AdHash != importer.AdHash(announcement) {
		t.Fatalf("the announcement is the ad: %+v", job)
	}
	posting.Page.Announcement = "Economist"
	if job, _ := importer.Job(board, posting); job.AdHash != importer.AdHash(posting.Page.Text) {
		t.Fatalf("a shorter announcement leaves the page: %+v", job)
	}
}
