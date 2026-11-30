package unit_test

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"jobs/internal/fetch"
	"jobs/internal/importer"
)

func retailFixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/retail/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func pacedReader(t *testing.T, host string, handler http.HandlerFunc) *fetch.Reader {
	t.Helper()
	return fetch.New(fetch.Options{AllowLoopback: true, Hosts: map[string]string{host: serverOf(t, handler)},
		Sleep: func(context.Context, time.Duration) error { return nil }})
}

func TestDedemanReadsItsWholeListInOneRequest(t *testing.T) {
	calls := 0
	reader := pacedReader(t, "recrutare.dedeman.ro", func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || r.URL.Path != "/api/sinapsi/jobs" || string(body) != `{"request":{"FilterByCity":""}}` ||
			r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		jsonAnswer(retailFixture(t, "dedeman-jobs.json"))(w, r)
	})
	postings, complete, err := reader.List(context.Background(), "dedeman", "dedeman", importer.Romania)
	if err != nil || !complete || calls != 1 {
		t.Fatalf("list: %v %v %d", complete, err, calls)
	}
	same(t, len(postings), 3)
	driver := postings[0]
	same(t, driver.Page.Title, "Sofer profesionist")
	same(t, driver.Page.Company, "Dedeman")
	same(t, driver.Page.City, "Bucuresti")
	same(t, driver.URL, "https://recrutare.dedeman.ro/detalii-post?id="+url.QueryEscape(driver.ID))
	bucharest, err := time.LoadLocation("Europe/Bucharest")
	if err != nil {
		t.Fatal(err)
	}
	same(t, driver.PostedAt.In(bucharest).Format("2006-01-02 15:04"), "2026-11-26 00:00")
	same(t, strings.Contains(driver.Page.Text, "Contract: perioada nedeterminata"), true)
	same(t, driver.NeedsDescribe(), false)

	accountant := postings[2]
	same(t, accountant.Page.Title, "Contabil sediu central")
	same(t, strings.Contains(accountant.Page.Text, "reconcilieri lunare"), true)
	same(t, strings.Contains(accountant.Page.Text, "Part-time"), true)
	for _, posting := range postings {
		if posting.ID == "00000000-0000-4000-8000-000000000001" {
			t.Fatal("a job that takes no applicants is left out")
		}
	}
	board := importer.Board{Company: "Dedeman", Platform: "dedeman", Board: "dedeman"}
	if _, ok := importer.Job(board, driver); ok {
		t.Fatal("a store job outside the domains a person can pick is not kept")
	}
	if job, ok := importer.Job(board, accountant); !ok || job.Company != "Dedeman" {
		t.Fatalf("an accountant is kept: %+v %v", job, ok)
	}
	if err := fetch.CheckBoard("dedeman", "other"); err == nil {
		t.Fatal("dedeman has one board")
	}

	broken := pacedReader(t, "recrutare.dedeman.ro", jsonAnswer(`{"Message":"error"}`))
	if _, _, err := broken.List(context.Background(), "dedeman", "dedeman", importer.Romania); reason(t, err) != fetch.NoJobData {
		t.Fatalf("an answer without the list: %v", err)
	}
}

func TestDigiSearchesEveryCountyOfItsDomainsAndKeepsAJobOnce(t *testing.T) {
	var mu sync.Mutex
	asked := map[string]bool{}
	reader := pacedReader(t, "www.digi.ro", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil || r.Method != http.MethodPost || r.URL.Path != "/cariere/search-xhr" ||
			r.PostForm.Get("action") != "assistanceSupportCareers" || r.PostForm.Get("company") != "Digi" {
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		county, industry := r.PostForm.Get("county"), r.PostForm.Get("industry")
		mu.Lock()
		asked[industry+"/"+county] = true
		mu.Unlock()
		if industry == "IT" && (county == "Bucuresti" || county == "Iasi") {
			html(retailFixture(t, "digi-search.html"))(w, r)
			return
		}
		html(`<!DOCTYPE html><html><body><p>Niciun job găsit!</p></body></html>`)(w, r)
	})
	postings, complete, err := reader.List(context.Background(), "digi", "digi", importer.Romania)
	if err != nil || !complete {
		t.Fatalf("list: %v %v", complete, err)
	}
	same(t, len(asked), 4*42)
	same(t, asked["Servicii clienti/Bucuresti"], false)
	same(t, len(postings), 2)
	first := postings[0]
	same(t, first.ID, "62240")
	same(t, first.Page.Title, "Consultant Servicii Clienti Limba Spaniola, Italiana")
	same(t, first.Page.City, "Bucuresti")
	same(t, first.Places[:3], []string{"Bucuresti", "Brasov", "Cluj-Napoca"})
	seen := map[string]bool{}
	for _, place := range first.Places {
		if seen[place] {
			t.Fatalf("a county is kept once: %v", first.Places)
		}
		seen[place] = true
	}
	same(t, seen["Iasi"], true)
	same(t, strings.HasPrefix(first.URL, "https://www.digi.ro/cariere/aplica/Consultant%20Servicii%20Clienti"), true)
	same(t, strings.HasSuffix(first.URL, "-62240"), true)
	same(t, strings.Contains(first.Page.Text, "preluarea apelurilor telefonice in limba spaniola"), true)
	same(t, postings[1].Page.Title, "Consultant Servicii Clienti")
	same(t, first.NeedsDescribe(), false)

	failing := pacedReader(t, "www.digi.ro", html(`<!DOCTYPE html><html><body><div class="msg msg-error">A apărut o eroare</div></body></html>`))
	if _, _, err := failing.List(context.Background(), "digi", "digi", importer.Romania); reason(t, err) != fetch.NoJobData {
		t.Fatalf("an error page: %v", err)
	}
}
