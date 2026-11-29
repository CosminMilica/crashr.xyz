package unit_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"jobs/internal/fetch"
	"jobs/internal/importer"
)

// bankFixture is a bank's answer of 2026-11-29, cut to a few jobs.
func bankFixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/banks/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func bankReader(t *testing.T, host string, handler http.HandlerFunc) *fetch.Reader {
	t.Helper()
	return fetch.New(fetch.Options{AllowLoopback: true, Hosts: map[string]string{host: serverOf(t, handler)}})
}

func jsonAnswer(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json;charset=UTF-8")
		fmt.Fprint(w, body)
	}
}

func avatureArticle(id int) string {
	return fmt.Sprintf(`<article class="article article--result"><h3><a href="https://careers.unicredit.eu/en_GB/jobsuche/JobDetail/Java-Developer/%d">Java Developer</a></h3>`+
		`<span class="job-info-icon job-info-icon_world">Romania</span></article>`, id)
}

func TestAvatureListsUniCreditsSearchAndReadsAJobsPage(t *testing.T) {
	first, last := bankFixture(t, "unicredit-search-page.html"), bankFixture(t, "unicredit-search-last.html")
	asked := []string{}
	reader := bankReader(t, "careers.unicredit.eu", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/en_GB/jobsuche/SearchJobs/":
			asked = append(asked, r.URL.RawQuery)
			switch r.URL.Query().Get("jobOffset") {
			case "0":
				html(first)(w, r)
			case "15":
				html(last)(w, r)
			default:
				html(page("", "<main>No results</main>"))(w, r)
			}
		case strings.HasSuffix(r.URL.Path, "/117446"):
			html(bankFixture(t, "unicredit-job.html"))(w, r)
		case strings.HasSuffix(r.URL.Path, "/114516"):
			html(page(ldJSON(`{"@type":"JobPosting","title":"Lead"}`), "<main>"+jobText+"</main>"))(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	ctx := context.Background()
	postings, complete, err := reader.List(ctx, "avature", "careers.unicredit.eu/en_GB/jobsuche", importer.Romania)
	if err != nil || !complete || len(postings) != 30 || len(asked) != 3 {
		t.Fatalf("list: %d %v %v %v", len(postings), complete, err, asked)
	}
	same(t, asked[1], "jobOffset=15&jobRecordsPerPage=15&search=Romania")
	byID := map[string]fetch.Posting{}
	for _, p := range postings {
		byID[p.ID] = p
	}
	middleware := byID["117446"]
	if middleware.URL != "https://careers.unicredit.eu/en_GB/jobsuche/JobDetail/Junior-Infrastructure-Engineer-Middleware-Engineer/117446" ||
		middleware.Page.Title != "Junior Infrastructure Engineer_Middleware Engineer" || !middleware.NeedsDescribe() {
		t.Fatalf("listed job: %+v", middleware)
	}
	same(t, middleware.Places, []string{"Romania"})
	if err := reader.Describe(ctx, &middleware); err != nil {
		t.Fatal(err)
	}
	same(t, middleware.Places, []string{"Romania", "București", "Iași"})
	same(t, *middleware.PostedAt, time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC))
	if middleware.Page.City != "București" || !strings.Contains(middleware.Page.Text, "What you'll be doing\nMiddleware Engineering & Design") {
		t.Fatalf("job page: %+v", middleware.Page)
	}
	job, ok := importer.Job(importer.Board{Company: "UniCredit Bank", Platform: "avature", Board: "careers.unicredit.eu/en_GB/jobsuche"}, middleware)
	if !ok || job.City != "Bucharest" || job.WorkMode != "hybrid" || len(job.Responsibilities) == 0 || len(job.Qualifications) == 0 {
		t.Fatalf("job: %+v %v", job, ok)
	}

	lead := byID["114516"]
	if err := reader.Describe(ctx, &lead); err != nil || lead.Page.City != "" || !strings.Contains(lead.Page.Text, "platform engineer") {
		t.Fatalf("a page without cities: %+v %v", lead.Page, err)
	}
	gone := byID["112361"]
	if err := reader.Describe(ctx, &gone); reason(t, err) != fetch.FetchFailed {
		t.Fatalf("a page gone: %v", err)
	}
}

func TestAvatureStopsOnARepeatedPageAndAtItsBound(t *testing.T) {
	repeated := page("", strings.Repeat(avatureArticle(1), 15))
	reader := bankReader(t, "careers.unicredit.eu", html(repeated))
	postings, complete, err := reader.List(context.Background(), "avature", "careers.unicredit.eu/en_GB/jobsuche", importer.Romania)
	if err != nil || !complete || len(postings) != 1 {
		t.Fatalf("repeated page: %d %v %v", len(postings), complete, err)
	}

	reader = bankReader(t, "careers.unicredit.eu", func(w http.ResponseWriter, r *http.Request) {
		offset, _ := strconv.Atoi(r.URL.Query().Get("jobOffset"))
		var b strings.Builder
		for i := 0; i < 15; i++ {
			b.WriteString(avatureArticle(offset + i))
		}
		b.WriteString(`<article class="article article--result"><h3>No link</h3></article>`)
		html(page("", b.String()))(w, r)
	})
	postings, complete, err = reader.List(context.Background(), "avature", "careers.unicredit.eu/en_GB/jobsuche", importer.Romania)
	if err != nil || complete || len(postings) != 5010 {
		t.Fatalf("bounded list: %d %v %v", len(postings), complete, err)
	}

	reader = bankReader(t, "careers.unicredit.eu", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) })
	if _, _, err := reader.List(context.Background(), "avature", "careers.unicredit.eu/en_GB/jobsuche", importer.Romania); reason(t, err) != fetch.FetchFailed {
		t.Fatalf("site down: %v", err)
	}
	for _, board := range []string{"careers.unicredit.eu", "careers.unicredit.eu/en_GB/jobsuche/", "localhost/jobs", "x.eu/jobs?q=1"} {
		if err := fetch.CheckBoard("avature", board); err == nil {
			t.Fatalf("board %q passed", board)
		}
	}
	if err := fetch.CheckBoard("avature", "careers.unicredit.eu/en_GB/jobsuche"); err != nil {
		t.Fatal(err)
	}
}

func TestMingleListsCECsJobsWithTheirAds(t *testing.T) {
	asked := []string{}
	reader := bankReader(t, "cec.mingle.ro", func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path+"?"+r.URL.RawQuery)
		jsonAnswer(bankFixture(t, "cec-jobs.json"))(w, r)
	})
	postings, complete, err := reader.List(context.Background(), "mingle", "cec", importer.Romania)
	if err != nil || !complete || len(postings) != 3 {
		t.Fatalf("list: %d %v %v", len(postings), complete, err)
	}
	same(t, asked, []string{"/api/boards/careers-page/jobs?company=cec&page=0&pageSize=100"})
	legal := postings[0]
	if legal.ID != "uhhmTQ" || legal.URL != "https://cec.mingle.ro/ro/apply/uhhmTQ" || legal.Page.City != "Bucuresti" ||
		legal.Page.Title != "Consilier Juridic - Serviciul Digitalizare si Produse noi" || legal.NeedsDescribe() ||
		!strings.HasPrefix(legal.Page.Text, "Ce vei face in acest rol?") {
		t.Fatalf("posting: %+v", legal)
	}
	same(t, legal.Places, []string{"Bucuresti"})
	if platform, board, ok := fetch.BoardOf("https://cec.mingle.ro/ro/apply/uhhmTQ"); !ok || platform != "mingle" || board != "cec" {
		t.Fatalf("board of a link: %s %s %v", platform, board, ok)
	}

	pages := 0
	reader = bankReader(t, "cec.mingle.ro", func(w http.ResponseWriter, r *http.Request) {
		pages++
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		jsonAnswer(fmt.Sprintf(`{"data":{"results":[{"uid":"a%d","title":"Analist IT","locations":[]},{"uid":"","title":"No id"}],`+
			`"pagination":{"totalCount":5,"hasNext":%v}}}`, page, page == 0))(w, r)
	})
	postings, complete, err = reader.List(context.Background(), "mingle", "cec", importer.Romania)
	if err != nil || complete || len(postings) != 2 || pages != 2 || postings[1].Page.City != "" {
		t.Fatalf("paged list short of its total: %+v %v %v", postings, complete, err)
	}

	reader = bankReader(t, "cec.mingle.ro", func(w http.ResponseWriter, r *http.Request) {
		jsonAnswer(`{"data":{"results":[{"uid":"x"}],"pagination":{"totalCount":9999,"hasNext":true}}}`)(w, r)
	})
	if postings, complete, err = reader.List(context.Background(), "mingle", "cec", importer.Romania); err != nil || complete || len(postings) != 1 {
		t.Fatalf("endless list: %d %v %v", len(postings), complete, err)
	}
	reader = bankReader(t, "cec.mingle.ro", jsonAnswer(`{"data":`))
	if _, _, err := reader.List(context.Background(), "mingle", "cec", importer.Romania); reason(t, err) != fetch.NoJobData {
		t.Fatalf("broken answer: %v", err)
	}
	reader = bankReader(t, "cec.mingle.ro", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	if _, _, err := reader.List(context.Background(), "mingle", "cec", importer.Romania); reason(t, err) != fetch.FetchFailed {
		t.Fatalf("site down: %v", err)
	}
}

func TestBancaTransilvaniaListsItsJobs(t *testing.T) {
	asked := ""
	reader := bankReader(t, "cariere.bancatransilvania.ro", func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Path + "?" + r.URL.RawQuery
		jsonAnswer(bankFixture(t, "bt-jobs.json"))(w, r)
	})
	ctx := context.Background()
	postings, complete, err := reader.List(ctx, "banca-transilvania", "banca-transilvania", importer.Romania)
	if err != nil || !complete || len(postings) != 3 {
		t.Fatalf("list: %d %v %v", len(postings), complete, err)
	}
	same(t, asked, "/hrscapi/api/CareersSite/jobOpenings?currentPage=1&itemsPerPage=500")
	analyst := postings[0]
	if analyst.ID != "analist-business-coordonare-operatiuni-2" || !analyst.InCountry ||
		analyst.URL != "https://cariere.bancatransilvania.ro/joburi-disponibile/analist-business-coordonare-operatiuni-2" ||
		analyst.Page.Title != "Analist business coordonare operatiuni" || !strings.Contains(analyst.Page.Text, "Ce vei face") {
		t.Fatalf("posting: %+v", analyst)
	}
	same(t, analyst.Places, []string{"BUCURESTI"})
	job, ok := importer.Job(importer.Board{Company: "Banca Transilvania", Platform: "banca-transilvania", Board: "banca-transilvania"}, postings[1])
	if !ok || job.City != "Bucharest" || len(job.Responsibilities) == 0 {
		t.Fatalf("job: %+v %v", job, ok)
	}

	reader = bankReader(t, "cariere.bancatransilvania.ro", jsonAnswer(`{"jobOpenings":[{"postSlug":"a","title":"IT"},{"title":"no slug"}],"totalItems":600}`))
	if postings, complete, err = reader.List(ctx, "banca-transilvania", "banca-transilvania", importer.Romania); err != nil || complete || len(postings) != 1 {
		t.Fatalf("more than a page: %d %v %v", len(postings), complete, err)
	}
	reader = bankReader(t, "cariere.bancatransilvania.ro", jsonAnswer(`{"jobOpenings":[]}`))
	if _, _, err := reader.List(ctx, "banca-transilvania", "banca-transilvania", importer.Romania); reason(t, err) != fetch.NoJobData {
		t.Fatalf("no total: %v", err)
	}
	reader = bankReader(t, "cariere.bancatransilvania.ro", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) })
	if _, _, err := reader.List(ctx, "banca-transilvania", "banca-transilvania", importer.Romania); reason(t, err) != fetch.FetchFailed {
		t.Fatalf("site down: %v", err)
	}
	if err := fetch.CheckBoard("banca-transilvania", "bt"); err == nil {
		t.Fatal("a wrong board passed")
	}
}

func TestLibraListsItsCardsAndReadsAnAd(t *testing.T) {
	reader := bankReader(t, "www.librabank.ro", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Cariere":
			html(bankFixture(t, "libra-list.html")+`<div class="card"><h3><a href="/Cariere/AI+Solutions+Architect/1470">AI Solutions Architect - Bucuresti</a></h3></div>`+
				`<div class="card"><h3><a href="/despre">Despre noi</a></h3></div>`+
				`<div class="card"><h3><a href="/Cariere/Ofiter+Credite/1500">Ofiter Credite</a></h3></div>`)(w, r)
		case "/Cariere/AI+Solutions+Architect/1470":
			html(bankFixture(t, "libra-job.html"))(w, r)
		case "/Cariere/Ofiter+Credite/1500":
			html(page("", "<main>"+jobText+"</main>"))(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	ctx := context.Background()
	postings, complete, err := reader.List(ctx, "libra", "libra", importer.Romania)
	if err != nil || !complete || len(postings) != 4 {
		t.Fatalf("list: %+v %v %v", postings, complete, err)
	}
	architect, antifraud, credit := postings[0], postings[1], postings[3]
	if architect.ID != "1470" || architect.URL != "https://www.librabank.ro/Cariere/AI+Solutions+Architect/1470" ||
		architect.Page.Title != "AI Solutions Architect" || architect.Page.City != "Bucuresti" || architect.Page.WorkMode != "hybrid" ||
		!architect.InCountry || !architect.NeedsDescribe() {
		t.Fatalf("posting: %+v", architect)
	}
	same(t, antifraud.Page.Title, "Antifraud Specialist (parteneri fintech) - Divizia Antifrauda")
	same(t, credit.Page.Title, "Ofiter Credite")
	if err := reader.Describe(ctx, &architect); err != nil || architect.Page.ReadFrom != "page_text" ||
		!strings.Contains(architect.Page.Text, "Despre job\n- Definesti arhitectura de referinta") || architect.Page.City != "Bucuresti" {
		t.Fatalf("ad: %+v %v", architect.Page, err)
	}
	job, ok := importer.Job(importer.Board{Company: "Libra Internet Bank", Platform: "libra", Board: "libra"}, architect)
	if !ok || job.City != "Bucharest" || len(job.Responsibilities) != 11 || len(job.Qualifications) != 11 {
		t.Fatalf("job: %+v %v", job, ok)
	}
	if err := reader.Describe(ctx, &credit); reason(t, err) != fetch.NoJobData {
		t.Fatalf("a page without the ad: %v", err)
	}
	gone := postings[2]
	if err := reader.Describe(ctx, &gone); reason(t, err) != fetch.FetchFailed {
		t.Fatalf("a page gone: %v", err)
	}

	reader = bankReader(t, "www.librabank.ro", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	if _, _, err := reader.List(ctx, "libra", "libra", importer.Romania); reason(t, err) != fetch.FetchFailed {
		t.Fatalf("site down: %v", err)
	}
	if err := fetch.CheckBoard("libra", "librabank"); err == nil {
		t.Fatal("a wrong board passed")
	}
}

func TestSitemapReadsBNPParibasPagesWithoutAJobPosting(t *testing.T) {
	const host, base = "www.romania.bnpparibas.com", "https://www.romania.bnpparibas.com/en/jobs/"
	_, reader := newSitemapSite(t, host, map[string]string{
		"/sitemap.xml":      `<sitemapindex><sitemap><loc>https://www.romania.bnpparibas.com/jobs-sitemap.xml</loc></sitemap></sitemapindex>`,
		"/jobs-sitemap.xml": urlset(base, base+"internal-senior-auditor/", base+"no-place/"),
	}, map[string]string{
		"/en/jobs/internal-senior-auditor/": bankFixture(t, "bnp-internal-auditor.html"),
		"/en/jobs/no-place/":                page("", "<main><h1>Java Developer</h1><p>"+jobText+"</p></main>"),
	})
	postings, complete, err := reader.List(context.Background(), "sitemap", host+"/en/jobs/", importer.Romania)
	if err != nil || !complete || len(postings) != 2 {
		t.Fatalf("list: %+v %v %v", postings, complete, err)
	}
	auditor := postings[0]
	same(t, auditor.ID, "internal-senior-auditor")
	same(t, auditor.Places, []string{"RO-Bucureşti-Bucureşti"})
	if auditor.Page.Title != "Internal Auditor" || auditor.Page.ReadFrom != "page_text" || auditor.PostedAt != nil {
		t.Fatalf("page: %+v", auditor.Page)
	}
	job, ok := importer.Job(importer.Board{Company: "BNP Paribas", Platform: "sitemap", Board: host + "/en/jobs/"}, auditor)
	if !ok || job.City != "Bucharest" || len(job.Responsibilities) == 0 || len(job.Qualifications) == 0 {
		t.Fatalf("job: %+v %v", job, ok)
	}
	if postings[1].Places != nil {
		t.Fatalf("a page naming no place: %+v", postings[1].Places)
	}
}
