package unit_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"jobs/internal/data/repositories"
	"jobs/internal/fetch"
	"jobs/internal/importer"
	"jobs/internal/models"
)

// checkingLister is a fakeLister that also checks links: gone links answer true, failing ones an error.
type checkingLister struct {
	*fakeLister
	gone    map[string]bool
	failing map[string]bool
	opened  []string
	onOpen  func()
}

func (c *checkingLister) Gone(_ context.Context, url string) (bool, error) {
	c.opened = append(c.opened, url)
	if c.onOpen != nil {
		c.onOpen()
	}
	if c.failing[url] {
		return false, errors.New("timeout")
	}
	return c.gone[url], nil
}

var runAt = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

func TestRunOnceClosesJobsNoListShowedForTwoWeeksButNotDatedOnes(t *testing.T) {
	store := &memoryImports{jobs: map[string]models.ImportedJob{}}
	im := importer.New(store, &fakeLister{}, nil, nil, freeLock, time.Millisecond).WithClock(func() time.Time { return runAt })
	im.RunOnce(context.Background())
	if !slices.Equal(store.stale, []string{"2026-11-15T12:00:00Z posturi-gov"}) {
		t.Fatalf("closes what no list showed since 14 days before the run, keeping the dated platforms: %v", store.stale)
	}
	failing := &memoryImports{jobs: map[string]models.ImportedJob{}, staleErr: errors.New("down")}
	importer.New(failing, &fakeLister{}, nil, nil, freeLock, time.Millisecond).RunOnce(context.Background())
	if len(failing.stale) != 1 {
		t.Fatalf("a failure is logged and the run ends: %v", failing.stale)
	}
}

func TestRunOnceChecksTheLinksOfAddedJobsAndClosesTheGoneOnes(t *testing.T) {
	gone, live, failing := uuid.New(), uuid.New(), uuid.New()
	store := &memoryImports{jobs: map[string]models.ImportedJob{}, links: []repositories.Link{
		{ID: gone, URL: "https://a.example/jobs/1"}, {ID: live, URL: "https://b.example/jobs/2"}, {ID: failing, URL: "https://c.example/jobs/3"},
	}}
	lister := &checkingLister{fakeLister: &fakeLister{}, gone: map[string]bool{"https://a.example/jobs/1": true},
		failing: map[string]bool{"https://c.example/jobs/3": true}}
	importer.New(store, lister, nil, nil, freeLock, time.Millisecond).RunOnce(context.Background())
	if want := []string{gone.String() + " true", live.String() + " false", failing.String() + " false"}; !slices.Equal(store.checks, want) {
		t.Fatalf("a gone link closes its job, a live or failing one is only marked checked: %v", store.checks)
	}

	notListed := &memoryImports{jobs: map[string]models.ImportedJob{}, links: store.links, linksErr: errors.New("down")}
	quiet := &checkingLister{fakeLister: &fakeLister{}}
	importer.New(notListed, quiet, nil, nil, freeLock, time.Millisecond).RunOnce(context.Background())
	if len(quiet.opened) != 0 {
		t.Fatalf("no links are opened when they cannot be listed: %v", quiet.opened)
	}

	notRecorded := &memoryImports{jobs: map[string]models.ImportedJob{}, links: store.links, checkedErr: errors.New("down")}
	stopped := &checkingLister{fakeLister: &fakeLister{}}
	importer.New(notRecorded, stopped, nil, nil, freeLock, time.Millisecond).RunOnce(context.Background())
	if len(stopped.opened) != 1 {
		t.Fatalf("a check that cannot be recorded stops the round: %v", stopped.opened)
	}

	plain := &memoryImports{jobs: map[string]models.ImportedJob{}, links: store.links}
	importer.New(plain, &fakeLister{}, nil, nil, freeLock, time.Millisecond).RunOnce(context.Background())
	if len(plain.checks) != 0 {
		t.Fatalf("a lister that cannot check links checks none: %v", plain.checks)
	}
}

func TestRunOnceStopsCheckingLinksWhenCancelled(t *testing.T) {
	store := &memoryImports{jobs: map[string]models.ImportedJob{}, links: []repositories.Link{
		{ID: uuid.New(), URL: "https://a.example/1"}, {ID: uuid.New(), URL: "https://a.example/2"},
	}}
	ctx, cancel := context.WithCancel(context.Background())
	lister := &checkingLister{fakeLister: &fakeLister{}, onOpen: cancel}
	importer.New(store, lister, nil, nil, freeLock, time.Hour).RunOnce(ctx)
	if len(lister.opened) != 1 || len(store.checks) != 1 {
		t.Fatalf("a cancelled run records the check it made and opens no more links: %v %v", lister.opened, store.checks)
	}
}

func TestReaderCallsALinkGoneOnlyWhenItAnswers404Or410(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/missing":
			http.NotFound(w, r)
		case "/removed":
			w.WriteHeader(http.StatusGone)
		case "/down":
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><body><h1>Platform Engineer</h1></body></html>"))
		}
	}))
	defer server.Close()
	reader := fetch.New(fetch.Options{AllowLoopback: true})
	for path, want := range map[string]bool{"/missing": true, "/removed": true, "/jobs/1": false} {
		if gone, err := reader.Gone(context.Background(), server.URL+path); err != nil || gone != want {
			t.Errorf("%s: gone %v, error %v", path, gone, err)
		}
	}
	if gone, err := reader.Gone(context.Background(), server.URL+"/down"); gone || err == nil {
		t.Errorf("a site that is down says nothing about the job: %v %v", gone, err)
	}
	if gone, err := reader.Gone(context.Background(), "ftp://example.com/jobs/1"); gone || err == nil {
		t.Errorf("a link that is not http(s) is refused: %v %v", gone, err)
	}
	if gone, err := reader.Gone(context.Background(), "http://%zz"); gone || err == nil {
		t.Errorf("a link that does not parse is refused: %v %v", gone, err)
	}
}
