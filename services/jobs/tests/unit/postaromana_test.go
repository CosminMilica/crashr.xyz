package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"jobs/internal/fetch"
	"jobs/internal/importer"
	"jobs/internal/models"
)

var postaNow = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

// postaServer answers the job listings with answer(page), a page's jobs and the total X-WP-Total states, recording the
// queries asked.
func postaServer(t *testing.T, answer func(page int) ([]any, string)) (*httptest.Server, *[]string) {
	t.Helper()
	asked := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/wp-json/wp/v2/job-listings" {
			http.NotFound(w, r)
			return
		}
		asked = append(asked, r.URL.RawQuery)
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		jobs, total := answer(page)
		if total != "" {
			w.Header().Set("X-WP-Total", total)
		}
		w.Header().Set("Content-Type", "application/json; charset=UTF-8")
		_ = json.NewEncoder(w).Encode(jobs)
	}))
	t.Cleanup(server.Close)
	return server, &asked
}

func postaReader(server *httptest.Server) *fetch.Reader {
	return fetch.New(fetch.Options{AllowLoopback: true, Hosts: map[string]string{"recrutare.posta-romana.ro": server.URL},
		Now: func() time.Time { return postaNow }, Sleep: func(context.Context, time.Duration) error { return nil }})
}

// postaFixture is six real listings of 2026-11-29, their ads cut before the application steps.
func postaFixture(t *testing.T) []any {
	t.Helper()
	raw, err := os.ReadFile("testdata/postaromana/job-listings.json")
	if err != nil {
		t.Fatal(err)
	}
	var jobs []any
	if err := json.Unmarshal(raw, &jobs); err != nil {
		t.Fatal(err)
	}
	return jobs
}

func TestPostaRomanaListsItsJobsAndKeepsTheOnesInTheDomains(t *testing.T) {
	jobs := postaFixture(t)
	server, asked := postaServer(t, func(int) ([]any, string) { return jobs, "6" })
	postings, complete, err := postaReader(server).List(context.Background(), "posta-romana", "posta-romana", importer.Romania)
	if err != nil || !complete || len(postings) != 6 || len(*asked) != 1 {
		t.Fatalf("list: %d %v %v %v", len(postings), complete, err, *asked)
	}
	same(t, (*asked)[0], "_fields=id%2Cdate_gmt%2Clink%2Ctitle%2Ccontent%2Cclass_list&page=1&per_page=100")
	byID := map[string]fetch.Posting{}
	for _, p := range postings {
		byID[p.ID] = p
	}

	dba := byID["61276"]
	if dba.URL != "https://recrutare.posta-romana.ro/job/database-administrator-la-fabrica-de-timbre-administrativ/" ||
		dba.Page.Title != "Database administrator · Fabrica de Timbre – Tipar digital, scanare și arhivare" || dba.Employer != "Poșta Română" ||
		dba.Page.Location != "București" || !dba.InCountry || dba.NeedsDescribe() || dba.Page.ClosesAt != nil || dba.Closed ||
		dba.PostedAt.Format(time.DateTime) != "2026-11-26 07:59:55" ||
		!strings.Contains(dba.Page.Text, "Descrierea postului:") || !strings.Contains(dba.Page.Text, "bazele de date") {
		t.Fatalf("posting: %+v", dba)
	}
	same(t, byID["56385"].Page.Location, "Bucuresti")
	same(t, byID["56385"].Page.Title, "Key account manager · Unitatea de Afaceri Servicii Financiare – Vânzări servicii financiare")

	courier := byID["61476"]
	if courier.Closed || courier.Page.ClosesAt == nil || courier.Page.ClosesAt.UTC().Format(time.DateTime) != "2027-05-25 21:59:59" {
		t.Fatalf("an ad's last day to apply is its closes_at: %+v", courier.Page.ClosesAt)
	}
	if past := byID["58249"]; !past.Closed || past.URL == "" {
		t.Fatalf("a job past its last day is closed: %+v", past)
	}

	board := importer.Board{Company: "Poșta Română", Platform: "posta-romana", Board: "posta-romana"}
	kept := map[string]models.ImportedJob{}
	for _, p := range postings {
		if job, ok := importer.Job(board, p); ok {
			kept[p.ID] = job
		}
	}
	if len(kept) != 3 || kept["61276"].Domains[0] != "it" || kept["57543"].Domains[0] != "accounting" || kept["50957"].Domains[0] != "it" {
		t.Fatalf("kept: %+v", kept)
	}
	same(t, kept["50957"].Title, "Software engineer · Administrația Centrală – Departament Transformare Digitală")
	if job := kept["61276"]; job.Company != "Poșta Română" || job.City != "Bucharest" || job.Country != "Romania" || job.Origin != "posta-romana" ||
		job.ExternalID != "61276" || job.ClosesAt != nil {
		t.Fatalf("job: %+v", job)
	}
}

// postaJobs are n listings from id first down, as the list answers them.
func postaJobs(first, n int) []any {
	jobs := []any{}
	for i := range n {
		id := first - i
		jobs = append(jobs, map[string]any{"id": id, "date_gmt": "2026-11-20T10:00:00", "link": fmt.Sprintf("https://recrutare.posta-romana.ro/job/%d/", id),
			"title": map[string]any{"rendered": "Curier Poștal la Oficiul poștal Iași 1 (P1)"}, "content": map[string]any{"rendered": "<p>Curier</p>"},
			"class_list": []string{"job_listing", "job_listing_region-iasi"}})
	}
	return jobs
}

func TestPostaRomanaPagesThroughItsTotal(t *testing.T) {
	server, asked := postaServer(t, func(page int) ([]any, string) {
		if page == 1 {
			return postaJobs(1000, 100), "150"
		}
		return postaJobs(900, 50), "150"
	})
	postings, complete, err := postaReader(server).List(context.Background(), "posta-romana", "posta-romana", importer.Romania)
	if err != nil || !complete || len(postings) != 150 || len(*asked) != 2 || !strings.Contains((*asked)[1], "page=2") {
		t.Fatalf("list: %d %v %v %v", len(postings), complete, err, *asked)
	}
	same(t, postings[0].Places, []string{"Oficiul poștal Iași 1", "Iasi"})

	shifted, _ := postaServer(t, func(page int) ([]any, string) {
		if page == 1 {
			return postaJobs(1000, 100), "150"
		}
		return postaJobs(901, 50), "150"
	})
	postings, complete, err = postaReader(shifted).List(context.Background(), "posta-romana", "posta-romana", importer.Romania)
	if err != nil || complete || len(postings) != 149 {
		t.Fatalf("a job seen twice while paging leaves the list partial: %d %v %v", len(postings), complete, err)
	}
}

func TestPostaRomanaChecksItsBoardAndStopsAtABrokenAnswer(t *testing.T) {
	same(t, fetch.CheckBoard("posta-romana", "posta-romana"), nil)
	if err := fetch.CheckBoard("posta-romana", "cluj"); err == nil {
		t.Fatal("another board fails")
	}
	for name, answer := range map[string]func(int) ([]any, string){
		"no total":     func(int) ([]any, string) { return postaJobs(10, 1), "" },
		"not the jobs": func(int) ([]any, string) { return []any{"x"}, "1" },
	} {
		server, _ := postaServer(t, answer)
		if _, _, err := postaReader(server).List(context.Background(), "posta-romana", "posta-romana", importer.Romania); reason(t, err) != fetch.NoJobData {
			t.Errorf("%s: %v", name, err)
		}
	}
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	t.Cleanup(down.Close)
	reader := fetch.New(fetch.Options{AllowLoopback: true, Hosts: map[string]string{"recrutare.posta-romana.ro": down.URL},
		Now: func() time.Time { return postaNow }, Sleep: func(context.Context, time.Duration) error { return nil }})
	for range 2 {
		_, _, err := reader.List(context.Background(), "posta-romana", "posta-romana", importer.Romania)
		if err == nil {
			t.Fatal("a refused list fails")
		}
	}
	if _, _, err := reader.List(context.Background(), "posta-romana", "posta-romana", importer.Romania); !errors.Is(err, fetch.ErrPaused) {
		t.Fatalf("two refusals pause the site for the run: %v", err)
	}
	reader.NewRun()
	if _, _, err := reader.List(context.Background(), "posta-romana", "posta-romana", importer.Romania); errors.Is(err, fetch.ErrPaused) {
		t.Fatalf("the next run calls it again: %v", err)
	}
}

func TestPostaRomanaImportClosesTheJobsTheListNoLongerShows(t *testing.T) {
	jobs := postaFixture(t)
	server, _ := postaServer(t, func(int) ([]any, string) { return jobs, "6" })
	store := &memoryImports{jobs: map[string]models.ImportedJob{}}
	board := importer.Board{Company: "Poșta Română", Platform: "posta-romana", Board: "posta-romana"}
	im := importer.New(store, postaReader(server), []importer.Board{board}, nil, freeLock, time.Millisecond).WithClock(func() time.Time { return postaNow })
	r := im.Import(context.Background(), board)
	if r.Err != nil || r.Listed != 6 || r.Kept != 3 || r.New != 3 || r.Partial || r.Closed != 1 {
		t.Fatalf("result: %+v", r)
	}
	same(t, store.ended, []string{"58249"})
	same(t, store.closed, []string{"posta-romana/posta-romana"})
}
