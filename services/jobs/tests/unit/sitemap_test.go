package unit_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"jobs/internal/fetch"
	"jobs/internal/importer"
)

// sitemapSite stands in for a career site: sitemaps by path, and job pages by path (fixtures of 2026-11-29) or by
// status, recording how often each path is asked.
type sitemapSite struct {
	mu       sync.Mutex
	sitemaps map[string]string
	pages    map[string]string
	status   map[string]int
	asked    map[string]int
	// other answers the paths it has nothing for, when set.
	other http.HandlerFunc
}

func (s *sitemapSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked[r.URL.Path]++
	if code := s.status[r.URL.Path]; code != 0 {
		w.WriteHeader(code)
		return
	}
	if body, ok := s.sitemaps[r.URL.Path]; ok {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		fmt.Fprint(w, body)
		return
	}
	if body, ok := s.pages[r.URL.Path]; ok {
		w.Header().Set("Content-Type", "text/html;charset=UTF-8")
		fmt.Fprint(w, body)
		return
	}
	if s.other != nil {
		s.other(w, r)
		return
	}
	http.NotFound(w, r)
}

func (s *sitemapSite) times(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked[path]
}

func newSitemapSite(t *testing.T, host string, sitemaps map[string]string, pages map[string]string) (*sitemapSite, *fetch.Reader) {
	t.Helper()
	site := &sitemapSite{sitemaps: sitemaps, pages: pages, status: map[string]int{}, asked: map[string]int{}}
	return site, fetch.New(fetch.Options{AllowLoopback: true, Hosts: map[string]string{host: serverOf(t, site)}})
}

func urlset(links ...string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
	for _, link := range links {
		b.WriteString("<url><loc>" + link + "</loc><lastmod>2026-11-28</lastmod></url>")
	}
	return b.String() + "</urlset>"
}

func sitemapFixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/sitemap/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestSitemapReadsBCRsMicrodataOnceAndOneCopyOfEachJob(t *testing.T) {
	const host, base = "erstegroup-careers.com", "https://erstegroup-careers.com"
	banker := sitemapFixture(t, "bcr-senior-private-banker.html")
	site, reader := newSitemapSite(t, host, map[string]string{"/sitemap.xml": urlset(
		base+"/job/Mittersill-Initiativbewerbung-Sparkasse-Mittersill/842489501/",
		base+"/bcr/job/Bucuresti-Senior-Private-Banker/1459182433/",
		base+"/bcr/job/Bucuresti-Senior-Private-Banker/1459182333/",
		base+"/bcr/job/",
		"https://example.com/bcr/job/Elsewhere/1/",
		"%zz",
		base+"/bcr/job/Cluj-Analist-Credite/1460000033/",
		base+"/bcr/job/Iasi-Expired/1460000133/",
	)}, map[string]string{
		"/bcr/job/Bucuresti-Senior-Private-Banker/1459182333/": banker,
		"/bcr/job/Iasi-Expired/1460000133/":                    page("", "<main><p>This job is no longer available.</p></main>"),
	})
	ctx := context.Background()
	postings, complete, err := reader.List(ctx, "sitemap", host+"/bcr/job/", importer.Romania)
	if err != nil || !complete || len(postings) != 1 {
		t.Fatalf("list: %+v %v %v", postings, complete, err)
	}
	p := postings[0]
	same(t, p.ID, "Bucuresti-Senior-Private-Banker/1459182333")
	same(t, p.URL, base+"/bcr/job/Bucuresti-Senior-Private-Banker/1459182333/")
	same(t, p.Places, []string{"Bucuresti, Romania"})
	same(t, *p.PostedAt, time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC))
	if p.Page.Title != "Senior Private Banker" || p.Page.ReadFrom != "json_ld" || p.Page.City != "" || p.NeedsDescribe() ||
		!strings.Contains(p.Page.Text, "\n") || p.Page.ClosesAt != nil {
		t.Fatalf("posting page: %+v", p.Page)
	}
	job, ok := importer.Job(importer.Board{Company: "BCR", Platform: "sitemap", Board: host + "/bcr/job/"}, p)
	if !ok || job.City != "Bucharest" || job.Country != "Romania" || job.ExternalID != p.ID || job.Company != "BCR" ||
		len(job.Responsibilities) != 6 || len(job.Qualifications) == 0 || len(job.Perks) == 0 {
		t.Fatalf("job: %+v %v", job, ok)
	}
	if site.times("/bcr/job/Bucuresti-Senior-Private-Banker/1459182433/") != 0 || site.times("/job/Mittersill-Initiativbewerbung-Sparkasse-Mittersill/842489501/") != 0 {
		t.Fatalf("read a copy or a page outside the board: %v", site.asked)
	}

	again, complete, err := reader.List(ctx, "sitemap", host+"/bcr/job/", importer.Romania)
	if err != nil || !complete || len(again) != 1 || again[0].ID != p.ID {
		t.Fatalf("second list: %+v %v %v", again, complete, err)
	}
	for _, path := range []string{"/bcr/job/Bucuresti-Senior-Private-Banker/1459182333/", "/bcr/job/Cluj-Analist-Credite/1460000033/", "/bcr/job/Iasi-Expired/1460000133/"} {
		if site.times(path) != 1 {
			t.Fatalf("%s read %d times: %v", path, site.times(path), site.asked)
		}
	}
}

func TestSitemapFollowsAnIndexKeepsTheCountryAndRetriesWhatFailed(t *testing.T) {
	const host, base = "careers.societegenerale.com", "https://careers.societegenerale.com/en/job-offers/"
	site, reader := newSitemapSite(t, host, map[string]string{
		"/sitemap.xml": `<?xml version="1.0"?><sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` +
			`<sitemap><loc>https://careers.societegenerale.com/sitemap-1.xml</loc></sitemap>` +
			`<sitemap><loc>https://careers.societegenerale.com/sitemap-2.xml</loc></sitemap></sitemapindex>`,
		"/sitemap-1.xml": urlset(),
		"/sitemap-2.xml": urlset(base+"c-technical-leader-260006F9-en", base+"administrator-operatiuni-curente-agentia-crisul-repede-bihor-26000L9Z-en",
			base+"algo-developer-260002H8-en", base+"down-26000AAA-en"),
	}, map[string]string{
		"/en/job-offers/c-technical-leader-260006F9-en":                                           sitemapFixture(t, "sg-cpp-technical-leader.html"),
		"/en/job-offers/administrator-operatiuni-curente-agentia-crisul-repede-bihor-26000L9Z-en": sitemapFixture(t, "sg-administrator-bihor.html"),
		"/en/job-offers/algo-developer-260002H8-en":                                               sitemapFixture(t, "sg-algo-developer-new-york.html"),
	})
	site.status["/en/job-offers/down-26000AAA-en"] = http.StatusServiceUnavailable
	ctx := context.Background()
	postings, complete, err := reader.List(ctx, "sitemap", host+"/en/job-offers/", importer.Romania)
	if err != nil || complete || len(postings) != 2 {
		t.Fatalf("list: %+v %v %v", postings, complete, err)
	}
	byID := map[string]fetch.Posting{}
	for _, p := range postings {
		byID[p.ID] = p
	}
	lead := byID["c-technical-leader-260006F9-en"]
	same(t, lead.Page.Title, "C++ Technical Leader - IT (Information Technology)")
	same(t, lead.Places, []string{"Bucuresti", "Romania", "Bucuresti, Bucuresti, Romania"})
	same(t, *lead.PostedAt, time.Date(2026, 3, 11, 0, 0, 0, 0, time.UTC))
	if !strings.HasPrefix(lead.Page.Text, "Responsibilities\nSociete Generale Global Solutions Centre") ||
		!strings.Contains(lead.Page.Text, "Profile required\nRequired/Must have:") || strings.Contains(lead.Page.Text, "Similar jobs") ||
		!strings.HasSuffix(lead.Page.Text, "could be subject to discrimination.") || lead.Page.ClosesAt != nil {
		t.Fatalf("a description run into one line reads from the page: %q", lead.Page.Text)
	}
	bihor := byID["administrator-operatiuni-curente-agentia-crisul-repede-bihor-26000L9Z-en"]
	same(t, bihor.Page.Title, "Administrator Operatiuni Curente - Agentia Crisul Repede / Bihor - Banking operations processing")
	same(t, bihor.Places, []string{"Romania", "Bihor, Romania"})
	if job, ok := importer.Job(importer.Board{Company: "Société Générale", Platform: "sitemap", Board: host + "/en/job-offers/"}, bihor); !ok ||
		job.Country != "Romania" || len(job.Responsibilities) == 0 {
		t.Fatalf("the Bihor branch job: %+v %v", job, ok)
	}

	delete(site.status, "/en/job-offers/down-26000AAA-en")
	site.pages["/en/job-offers/down-26000AAA-en"] = sitemapFixture(t, "sg-cpp-technical-leader.html")
	postings, complete, err = reader.List(ctx, "sitemap", host+"/en/job-offers/", importer.Romania)
	if err != nil || !complete || len(postings) != 3 {
		t.Fatalf("relist: %d %v %v", len(postings), complete, err)
	}
	if site.times("/en/job-offers/algo-developer-260002H8-en") != 1 || site.times("/en/job-offers/down-26000AAA-en") != 2 {
		t.Fatalf("pages read: %v", site.asked)
	}
}

func TestSitemapBoardsAndFailures(t *testing.T) {
	for _, board := range []string{"example.com", "example.com/jobs", "localhost/jobs/", "example.com/jobs/?q=1", "https://example.com/jobs/"} {
		if err := fetch.CheckBoard("sitemap", board); err == nil {
			t.Fatalf("board %q passed", board)
		}
	}
	if err := fetch.CheckBoard("sitemap", "example.com/jobs/"); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	site, reader := newSitemapSite(t, "example.com", map[string]string{"/sitemap.xml": "<urlset><url><loc>"}, nil)
	if _, _, err := reader.List(ctx, "sitemap", "example.com/jobs/", importer.Romania); reason(t, err) != fetch.NoJobData {
		t.Fatalf("broken sitemap: %v", err)
	}
	site.sitemaps["/sitemap.xml"] = `<sitemapindex><sitemap><loc>https://elsewhere.example/sitemap.xml</loc></sitemap></sitemapindex>`
	if _, _, err := reader.List(ctx, "sitemap", "example.com/jobs/", importer.Romania); reason(t, err) != fetch.FetchFailed {
		t.Fatalf("index pointing to another site: %v", err)
	}
	site.status["/sitemap.xml"] = http.StatusInternalServerError
	if _, _, err := reader.List(ctx, "sitemap", "example.com/jobs/", importer.Romania); reason(t, err) != fetch.FetchFailed {
		t.Fatalf("sitemap down: %v", err)
	}
}

func TestSitemapStopsAtItsBoundsAndWhenCancelled(t *testing.T) {
	const posting = `{"@type":"JobPosting","title":"Java Developer","datePosted":"2026-11-20T09:30:00+02:00",` +
		`"jobLocation":{"address":{"addressLocality":"Cluj-Napoca","addressCountry":"RO"}},"description":"<p>Java</p><p>Spring</p>"}`
	links := make([]string, 5001)
	for i := range links {
		links[i] = fmt.Sprintf("https://example.com/jobs/java-%05d", i)
	}
	index := `<sitemapindex>`
	for i := 0; i < 21; i++ {
		index += "<sitemap><loc>https://example.com/s.xml</loc></sitemap>"
	}
	site, reader := newSitemapSite(t, "example.com", map[string]string{"/sitemap.xml": index + "</sitemapindex>", "/s.xml": urlset(links...)}, nil)
	site.other = html(page(ldJSON(posting), ""))
	postings, complete, err := reader.List(context.Background(), "sitemap", "example.com/jobs/", importer.Romania)
	if err != nil || complete || len(postings) != 1000 {
		t.Fatalf("bounded list: %d %v %v", len(postings), complete, err)
	}
	same(t, *postings[0].PostedAt, time.Date(2026, 11, 20, 7, 30, 0, 0, time.UTC))
	same(t, postings[0].Places, []string{"Cluj-Napoca", "RO"})
	if site.times("/s.xml") != 19 {
		t.Fatalf("sitemaps read: %d", site.times("/s.xml"))
	}

	paced := fetch.New(fetch.Options{AllowLoopback: true, PagePause: time.Hour, Hosts: map[string]string{"example.com": serverOf(t, site)}})
	for _, sitemap := range []string{urlset(links[:2]...), index + "</sitemapindex>"} {
		site.sitemaps["/sitemap.xml"] = sitemap
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		_, _, err := paced.List(ctx, "sitemap", "example.com/jobs/", importer.Romania)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("a list out of time waits no more: %v", err)
		}
	}
}

func serverOf(t *testing.T, handler http.Handler) string {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server.URL
}

func TestReadsJobPostingMicrodata(t *testing.T) {
	ctx := context.Background()
	marked := `<div itemscope itemtype="https://schema.org/JobPosting"><h1 itemprop="title">Data Engineer</h1>` +
		`<time itemprop="datePosted" datetime="2026-11-02">2 Nov</time><span itemprop="jobLocation" itemscope>` +
		`<span itemprop="address" itemscope><span itemprop="addressLocality">Iași</span><meta itemprop="addressCountry" content="RO"></span></span>` +
		`<div itemprop="description"><p>Spark and Airflow.</p><ul><li>Python</li></ul></div></div>`
	got, err := testReader.Read(ctx, serverOf(t, html(page("", marked))))
	if err != nil || got.ReadFrom != "json_ld" || got.Title != "Data Engineer" || got.City != "Iași" || got.Country != "RO" ||
		got.Text != "Spark and Airflow.\n- Python" {
		t.Fatalf("microdata: %+v %v", got, err)
	}

	untitled := `<main><div itemscope itemtype="http://schema.org/JobPosting"><div itemprop="description"><p>` + jobText + `</p></div></div></main>`
	if got, err = testReader.Read(ctx, serverOf(t, html(page("", untitled)))); err != nil || got.ReadFrom != "page_text" {
		t.Fatalf("microdata without a title reads the page: %+v %v", got, err)
	}

	unmatched := ldJSON(`{"@type":"JobPosting","title":"QA","description":"Intro text and more"}`)
	got, err = testReader.Read(ctx, serverOf(t, html(page(unmatched, "<main><p>Intro text</p><p>Other</p></main>"))))
	if err != nil || got.Text != "Intro text and more" {
		t.Fatalf("a description the page does not end keeps its own text: %+v %v", got, err)
	}
}
