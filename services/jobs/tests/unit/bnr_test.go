package unit_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"jobs/internal/fetch"
	"jobs/internal/importer"
	"jobs/internal/models"
)

var bnrNow = time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)

// bnrSite answers the site's blocks and pages from the trimmed real ones of 2026-11-29: the list (six rows), a job's
// page, which only names its block, and that block (the audit post's, for every job); a field set overrides its file. It
// records the forms asked.
type bnrSite struct {
	list  string
	page  string
	block string
	asked []string
}

func (s *bnrSite) serve(t *testing.T) *httptest.Server {
	t.Helper()
	read := func(name string) string {
		raw, err := os.ReadFile("testdata/bnr/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	if s.list == "" {
		s.list = read("list.html")
	}
	if s.page == "" {
		s.page = read("job.html")
	}
	if s.block == "" {
		s.block = read("job-block.html")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/blocks":
			_ = r.ParseForm()
			s.asked = append(s.asked, r.PostForm.Encode())
			if r.PostForm.Get("bid") == "3974" {
				_, _ = w.Write([]byte(s.list))
			} else {
				_, _ = w.Write([]byte(s.block))
			}
		case r.Method == http.MethodGet:
			_, _ = w.Write([]byte(s.page))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func bnrReader(server *httptest.Server) *fetch.Reader {
	return fetch.New(fetch.Options{AllowLoopback: true, Hosts: map[string]string{"www.bnr.ro": server.URL},
		Now: func() time.Time { return bnrNow }, Sleep: func(context.Context, time.Duration) error { return nil }})
}

func TestBNRListsItsVacanciesAndReadsAJobsAd(t *testing.T) {
	site := &bnrSite{}
	reader := bnrReader(site.serve(t))
	ctx := context.Background()
	postings, complete, err := reader.List(ctx, "bnr", "bnr", importer.Romania)
	if err != nil || !complete || len(postings) != 6 {
		t.Fatalf("list: %d %v %v", len(postings), complete, err)
	}
	same(t, site.asked, []string{"bid=3974&currentSlug=3025-posturi-vacante"})
	closed := []string{}
	for _, p := range postings {
		if p.Closed {
			closed = append(closed, p.ID)
		}
	}
	same(t, closed, []string{"25946", "25908", "26027", "25754"})
	same(t, postings[5].Page.Title, "Referent de specialitate (studii juridice) la Compartiment conformitate")

	first := postings[0]
	if first.ID != "26047" || first.URL != "https://www.bnr.ro/26047-2026-11-05-referent-de-specialitate-la-directia-statistica-serviciul-statistica-monetara-si-financiara" ||
		first.Page.Title != "Referent de specialitate la Direcția statistică, Serviciul statistică monetară și financiară" ||
		first.Employer != "Banca Națională a României" || first.Page.Location != "București" || first.Page.City != "Bucharest" || !first.InCountry ||
		first.PostedAt.Format(time.DateOnly) != "2026-11-05" || first.Page.ClosesAt.UTC().Format(time.DateTime) != "2026-11-18 21:59:59" ||
		!first.NeedsDescribe() {
		t.Fatalf("posting: %+v", first)
	}

	if err := reader.Describe(ctx, &first); err != nil {
		t.Fatal(err)
	}
	same(t, site.asked[1], "bid=29231&currentSlug=26047-2026-11-05-referent-de-specialitate-la-directia-statistica-serviciul-statistica-monetara-si-financiara")
	if !strings.HasPrefix(first.Page.Text, "Responsabilitățile postului:\n- efectuează misiuni de audit intern") ||
		!strings.Contains(first.Page.Text, "Condiții obligatorii:") || strings.Contains(first.Page.Text, "@") {
		t.Fatalf("ad: %q", first.Page.Text)
	}

	board := importer.Board{Company: "Banca Națională a României", Platform: "bnr", Board: "bnr"}
	job, ok := importer.Job(board, first)
	if !ok || job.Title != "Referent de specialitate · Serviciul statistică monetară și financiară" || job.Domains[0] != "accounting" ||
		job.Company != "Banca Națională a României" || job.City != "Bucharest" || job.Origin != "bnr" || job.ClosesAt == nil {
		t.Fatalf("job: %+v %v", job, ok)
	}
	if _, ok := importer.Job(board, postings[3]); ok {
		t.Fatal("a procurement post is not kept")
	}
}

func TestBNRImportClosesByDeadlineAndByAbsence(t *testing.T) {
	site := &bnrSite{}
	store := &memoryImports{jobs: map[string]models.ImportedJob{}}
	board := importer.Board{Company: "Banca Națională a României", Platform: "bnr", Board: "bnr"}
	im := importer.New(store, bnrReader(site.serve(t)), []importer.Board{board}, nil, freeLock, time.Millisecond).WithClock(func() time.Time { return bnrNow })
	r := im.Import(context.Background(), board)
	if r.Err != nil || r.Listed != 6 || r.Kept != 1 || r.New != 1 || r.Partial || r.Closed != 3 {
		t.Fatalf("result: %+v", r)
	}
	same(t, store.ended, []string{"25946", "25908", "26027", "25754"})
	same(t, store.closed, []string{"bnr/bnr"})
	if _, kept := store.jobs["26047"]; !kept {
		t.Fatalf("jobs: %+v", store.jobs)
	}
}

func TestBNRFailsOnAPageWithoutItsAdAndChecksItsBoard(t *testing.T) {
	same(t, fetch.CheckBoard("bnr", "bnr"), nil)
	if err := fetch.CheckBoard("bnr", "posturi"); err == nil {
		t.Fatal("another board fails")
	}
	ctx := context.Background()

	more := &bnrSite{list: `<div class="row-vpost"><div class="row"><div class="col-lg-3"><p>Economist</p></div>
<div class="col-lg-3"><p>Direcția stabilitate financiară</p><p>București</p></div>
<div class="col-lg-1"><a href="/despre">Detalii</a></div></div></div>
<div class="row-vpost"><div class="row"><div class="col-lg-3"><p>Economist</p></div>
<div class="col-lg-3"><p>Direcția stabilitate financiară</p><p>București</p></div>
<div class="col-lg-1"><a href="/25756-economist">Detalii</a></div></div></div>
<div class="row-vpost"><div class="row"><div class="col-lg-3"><p></p></div></div></div>
<div class="pagination-controls" data-total-pages="2"></div>`}
	postings, complete, err := bnrReader(more.serve(t)).List(ctx, "bnr", "bnr", importer.Romania)
	if err != nil || complete || len(postings) != 1 || postings[0].ID != "25756" || postings[0].PostedAt != nil || postings[0].Page.ClosesAt != nil ||
		postings[0].Page.Title != "Economist la Direcția stabilitate financiară" {
		t.Fatalf("a list of more pages is partial, a row without a job link is skipped: %+v %v %v", postings, complete, err)
	}

	for name, site := range map[string]*bnrSite{
		"no block":    {page: `<html><body><main><div id="wrapper"></div></main></body></html>`},
		"bad block":   {page: `<html><body><div class="block-wrapper" id="x1"></div></body></html>`},
		"no ad in it": {block: `<div class="post-vacant"><h1>Economist</h1></div>`},
	} {
		reader := bnrReader(site.serve(t))
		postings, _, err := reader.List(ctx, "bnr", "bnr", importer.Romania)
		if err != nil {
			t.Fatal(err)
		}
		if err := reader.Describe(ctx, &postings[0]); reason(t, err) != fetch.NoJobData {
			t.Errorf("%s: %v", name, err)
		}
	}

	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	t.Cleanup(down.Close)
	if _, _, err := bnrReader(down).List(ctx, "bnr", "bnr", importer.Romania); reason(t, err) != fetch.FetchFailed {
		t.Fatalf("a failed list fails: %v", err)
	}
}
