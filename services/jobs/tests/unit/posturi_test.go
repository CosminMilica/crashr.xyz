package unit_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"jobs/internal/fetch"
	"jobs/internal/importer"
	"jobs/internal/models"
)

// posturiCard is a card of posturi.gov.ro's list as it serves it.
func posturiCard(href, place, institution, title, published, class string) string {
	return `<a class="pg-card pg-card--link` + class + `" href="` + href + `" aria-label="Vezi anunțul: ` + title + `">
  <div class="pg-card-top">
    <div class="pg-card-s pg-card-city"><svg class="pg-ico-city" viewBox="0 0 24 24"><path d="M12 2"/></svg><span>` + place + `</span></div>
    <div class="pg-card-ttl">
      <div class="pg-card-inst">` + institution + `</div>
      <div class="pg-card-h" title="` + title + `">
    ` + title + `</div>
    </div>
  </div>
  <div class="pg-card-tags"><span class="pg-tag pg-tag-warm">Funcție contractuală</span><span class="pg-tag pg-tag-tip-permanent">Permanent</span></div>
  <div class="pg-card-foot"><div class="pg-card-published">
    Data publicării: ` + published + `</div></div>
</a>`
}

// posturiListPage is a list page with its cards and the page links the site shows: the first, the current one's
// neighbours and the last.
func posturiListPage(county string, page, last int, cards ...string) string {
	links := []string{}
	for n := 1; n <= last; n++ {
		switch {
		case n == page:
			links = append(links, fmt.Sprintf(`<li><span aria-current="page" class="page-numbers current">%d</span></li>`, n))
		case n == 1 || n == last || n == page+1 || n == page-1:
			links = append(links, fmt.Sprintf(`<li><a class="page-numbers" href="/toate-posturile/?pg_city=%s&#038;pg_page=%d">%d</a></li>`, county, n, n))
		}
	}
	if page < last {
		links = append(links, fmt.Sprintf(`<li><a class="next page-numbers" href="/toate-posturile/?pg_city=%s&#038;pg_page=%d">»</a></li>`, county, page+1))
	}
	return `<html><body><section class="pg-arc"><form class="pg-arc-filter"><select class="pg-arc-select" name="pg_city">
<option value="iasi">Iași</option></select></form>
<div class="pg-arc-head"><a class="pg-arc-all" href="/toate-posturile/?pg_city=` + county + `&#038;pg_page=1">Vezi toate</a></div>
<div class="pg-arc-grid">` + strings.Join(cards, "\n") + `</div>
<nav class="pg-arc-pagi" aria-label="Paginare joburi"><ul class='page-numbers'>` + strings.Join(links, "\n") + `</ul></nav>
</section></body></html>`
}

// posturiJobPage is a job's page as the site serves it, trimmed: the head card, the announcement, the contact card.
func posturiJobPage(title, kind, deadline string) string {
	return `<html><head><script type="application/ld+json">{"@context":"https://schema.org/","@type":"JobPosting","title":"` + title + `",
"description":"<p>Other text</p>","validThrough":"` + deadline + `T23:59:59+03:00"}</script></head><body>
<div class="pg-wrap pg-job-single pg-saas">
  <div class="pg-topbar"><nav class="pg-breadcrumbs"><a href="https://posturi.gov.ro/">Acasă</a><span aria-current="page">` + title + `</span></nav></div>
  <div class="pg-cardstack">
    <div class="pg-jobcard">
      <span class="pg-status is-live"><span class="pg-status-dot"></span>Publicat</span>
      <div class="pg-jobcard-head"><div class="pg-logo-badge">PM</div><div>
        <h1 class="pg-title">` + title + `</h1>
        <div class="pg-subline"><span>Primăria Municipiului Iași</span><span class="pg-subline-sep">&middot;</span><span>Iași</span></div>
      </div></div>
      <div class="pg-pills"><span class="pg-pill">Permanent</span><span class="pg-pill">Funcție publică</span><span class="pg-pill">` + kind + `</span></div>
      <a class="pg-btn-pill" href="https://posturi.gov.ro/wp-content/uploads/2026/11/anunt.pdf"><span class="pg-ico"><svg/></span>Deschide anunțul</a>
      <div class="pg-meta-line">Publicat pe 2026-11-27 &middot; Termen <strong class="pg-meta-deadline">` + deadline + `</strong></div>
    </div>
    <div class="pg-jobcard">
      <div class="pg-card-label">Despre acest post</div>
      <div class="pg-prose">
        <p>Primăria Municipiului Iași organizează concurs pentru ocuparea postului vacant de <strong>contabil șef</strong>.</p>
<p><strong><u>Condiţii specifice:</u></strong></p>
<ol>
<li>studii superioare economice;</li>
<li>vechime în specialitate minimum 5 ani.</li>
</ol>
<table>
<tbody>
<tr>
<td width="300">Depunere dosare</td>
<td width="234">26.11.2026 – 11.12.2026</td>
</tr>
</tbody>
</table>
      </div>
      <div class="pg-flat-actions"><button class="pg-link-btn" type="button" data-pg-copy="x">Copiază link</button></div>
    </div>
    <div class="pg-jobcard">
      <div class="pg-card-label">Contact / Angajator</div>
      <div class="pg-contact-row"><div class="pg-mini-k">Email</div><div class="pg-mini-v"><a href="mailto:resurse@primaria-iasi.ro">resurse@primaria-iasi.ro</a></div></div>
    </div>
  </div>
</div></body></html>`
}

// posturiServer answers Iași's list over three pages and the job pages; asked records the list pages read.
func posturiServer(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	asked := []string{}
	site := "https://posturi.gov.ro/joburi/"
	pages := map[string][]string{
		"1": {
			posturiCard(site+"contabil-sef/", "IAŞI, Iași", "Primăria Municipiului Iași", "CONTABIL ȘEF, GRAD IA", "25.11.2026", ""),
			posturiCard(site+"sofer-microbuz-scolar-116/", "Iași", "Liceul Tehnologic &#8222;Petre P. Carp&#8221; Țibănești", "ȘOFER MICROBUZ ȘCOLAR", "26.11.2026", ""),
		},
		"2": {
			posturiCard(site+"expert-financiar/", "Pașcani · Iași", "Spitalul Municipal Pașcani", "Expert financiar debutant", "20.10.2026", ""),
			posturiCard("https://posturi.gov.ro/despre/", "Iași", "Elsewhere", "Not a job", "20.10.2026", ""),
			posturiCard(site+"no-title/", "Iași", "Nobody", "", "20.10.2026", ""),
		},
		"3": {
			posturiCard(site+"missing/", "Iași", "Universitatea Tehnică", "Inspector resurse umane", "01.10.2026", ""),
			posturiCard("https://posturi.gov.ro/?post_type=pg_job&#038;p=16458", "IAŞI, Iași", "Școala Gimnazială", "Contabil", "14.08.2026", " pg-card--cancelled"),
		},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		switch r.URL.Path {
		case "/toate-posturile/":
			county, page := r.URL.Query().Get("pg_city"), r.URL.Query().Get("pg_page")
			asked = append(asked, county+"/"+page)
			number := 0
			_, _ = fmt.Sscan(page, &number)
			_, _ = w.Write([]byte(posturiListPage(county, number, 3, pages[page]...)))
		case "/joburi/contabil-sef/":
			_, _ = w.Write([]byte(posturiJobPage("CONTABIL ȘEF", "Funcții de conducere", "2099-12-22")))
		case "/joburi/expert-financiar/":
			_, _ = w.Write([]byte(posturiJobPage("Expert financiar debutant", "Funcții de execuție", "2020-01-10")))
		case "/joburi/missing/":
			_, _ = w.Write([]byte(`<html><body><h1 class="pg-title">Inspector resurse umane</h1></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server, &asked
}

// posturiNow is the clock the posturi tests read: 2026-11-29 12:00 UTC.
var posturiNow = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

// posturiReader reads the site from server on a stopped clock, recording the waits its pacing asks for instead of
// sleeping.
func posturiReader(server *httptest.Server) (*fetch.Reader, *[]time.Duration) {
	waits := []time.Duration{}
	reader := fetch.New(fetch.Options{AllowLoopback: true, PagePause: time.Hour, Hosts: map[string]string{"posturi.gov.ro": server.URL},
		Now: func() time.Time { return posturiNow },
		Sleep: func(_ context.Context, d time.Duration) error {
			waits = append(waits, d)
			return nil
		}})
	return reader, &waits
}

func TestPosturiListsACountyAcrossItsPages(t *testing.T) {
	server, asked := posturiServer(t)
	reader, waits := posturiReader(server)
	postings, complete, err := reader.List(context.Background(), "posturi-gov", "iasi", importer.Romania)
	if err != nil || !complete {
		t.Fatalf("list: %v %v", complete, err)
	}
	same(t, *asked, []string{"iasi/1", "iasi/2", "iasi/3"})
	if len(*waits) != 2 || (*waits)[0] < 3*time.Second || (*waits)[1] > 3300*time.Millisecond {
		t.Fatalf("pages are 3 s apart, with a little jitter, whatever PagePause says: %v", *waits)
	}
	ids := []string{}
	for _, p := range postings {
		ids = append(ids, p.ID)
	}
	same(t, ids, []string{"contabil-sef", "sofer-microbuz-scolar-116", "expert-financiar", "missing"})

	first := postings[0]
	if first.URL != "https://posturi.gov.ro/joburi/contabil-sef/" || first.Employer != "Primăria Municipiului Iași" || first.Page.Company != first.Employer ||
		first.Page.Title != "Contabil șef, grad IA" || first.Page.City != "Iași" || first.Places[0] != "IAŞI, Iași" || !first.InCountry ||
		first.Page.Country != "Romania" || first.Page.WorkMode != "" || first.Page.ReadFrom != "page_text" ||
		first.PostedAt.Format(time.DateOnly) != "2026-11-25" || !first.NeedsDescribe() {
		t.Fatalf("posting: %+v", first)
	}
	same(t, postings[1].Employer, "Liceul Tehnologic „Petre P. Carp” Țibănești")
	same(t, []string{postings[1].Places[0], postings[1].Page.City}, []string{"Iași", "Iași"})
	same(t, []string{postings[2].Places[0], postings[2].Page.City, postings[2].Page.Title, postings[2].Page.Level},
		[]string{"Pașcani, Iași", "Pașcani", "Expert financiar debutant", "junior"})
}

func TestPosturiReadsAJobsPageAndClosesOnePastItsDeadline(t *testing.T) {
	server, _ := posturiServer(t)
	reader, _ := posturiReader(server)
	ctx := context.Background()
	postings, _, err := reader.List(ctx, "posturi-gov", "iasi", importer.Romania)
	if err != nil {
		t.Fatal(err)
	}

	open := postings[0]
	if err := reader.Describe(ctx, &open); err != nil {
		t.Fatal(err)
	}
	same(t, open.Page.Text, "Primăria Municipiului Iași organizează concurs pentru ocuparea postului vacant de contabil șef.\n"+
		"Condiţii specifice:\n- studii superioare economice;\n- vechime în specialitate minimum 5 ani.\nDepunere dosare 26.11.2026 – 11.12.2026")
	same(t, strings.Contains(open.Page.Text, "resurse@primaria-iasi.ro") || strings.Contains(open.Page.Text, "Other text"), false)
	same(t, []string{open.Page.Title, open.Page.Level, open.PostedAt.Format(time.DateOnly)}, []string{"Contabil șef, grad IA", "lead", "2026-11-25"})

	job, ok := importer.Job(importer.Board{Company: "Posturi.gov.ro", Platform: "posturi-gov", Board: "iasi"}, open)
	if !ok || job.Company != "Primăria Municipiului Iași" || job.City != "Iași" || job.Country != "Romania" || job.Domains[0] != "accounting" ||
		job.Origin != "posturi-gov" || job.ExternalID != "contabil-sef" || job.Board != "iasi" {
		t.Fatalf("job: %+v %v", job, ok)
	}

	closed := postings[2]
	if err := reader.Describe(ctx, &closed); !errors.Is(err, fetch.ErrClosed) || reason(t, err) != fetch.NoJobData {
		t.Fatalf("a job past its deadline is closed: %v", err)
	}
	missing := postings[3]
	if err := reader.Describe(ctx, &missing); errors.Is(err, fetch.ErrClosed) || reason(t, err) != fetch.NoJobData {
		t.Fatalf("a page without the announcement: %v", err)
	}
	gone := postings[1]
	if err := reader.Describe(ctx, &gone); reason(t, err) != fetch.FetchFailed {
		t.Fatalf("a page that is gone: %v", err)
	}
}

func TestPosturiImportClosesAJobPastItsDeadline(t *testing.T) {
	server, _ := posturiServer(t)
	store := &memoryImports{jobs: map[string]models.ImportedJob{}}
	board := importer.Board{Company: "Posturi.gov.ro", Platform: "posturi-gov", Board: "iasi"}
	reader, _ := posturiReader(server)
	im := importer.New(store, reader, []importer.Board{board}, nil, freeLock, time.Millisecond)
	r := im.Import(context.Background(), board)
	if r.Err != nil || r.Listed != 4 || r.Kept != 1 || r.New != 1 || r.Unread != 1 || r.Partial {
		t.Fatalf("result: %+v", r)
	}
	if _, kept := store.jobs["expert-financiar"]; kept || store.jobs["contabil-sef"].Company != "Primăria Municipiului Iași" {
		t.Fatalf("jobs: %+v", store.jobs)
	}
	same(t, store.seen, []string{"missing"})
	same(t, store.closed, []string{"posturi-gov/iasi"})
}

func TestPosturiChecksItsBoardsAndStopsAtABrokenAnswer(t *testing.T) {
	same(t, fetch.CheckBoard("posturi-gov", "bistrita-nasaud"), nil)
	for _, board := range []string{"IS", "Iasi", "", "iasi/1"} {
		if err := fetch.CheckBoard("posturi-gov", board); err == nil || !strings.Contains(err.Error(), "county slug") {
			t.Errorf("%q: %v", board, err)
		}
	}
	if _, err := importer.ParseBoards([]byte("boards:\n  - {company: Posturi.gov.ro, platform: posturi-gov, board: cluj}\n")); err != nil {
		t.Fatal(err)
	}

	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}"))
	}))
	t.Cleanup(broken.Close)
	reader := fetch.New(fetch.Options{AllowLoopback: true, Hosts: map[string]string{"posturi.gov.ro": broken.URL}})
	if _, _, err := reader.List(context.Background(), "posturi-gov", "iasi", importer.Romania); reason(t, err) != fetch.FetchFailed {
		t.Fatalf("an answer that is not a page fails: %v", err)
	}

	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(posturiListPage("olt", 1, 0)))
	}))
	t.Cleanup(empty.Close)
	reader = fetch.New(fetch.Options{AllowLoopback: true, Hosts: map[string]string{"posturi.gov.ro": empty.URL}})
	if postings, complete, err := reader.List(context.Background(), "posturi-gov", "olt", importer.Romania); err != nil || !complete || len(postings) != 0 {
		t.Fatalf("a county with no jobs: %v %v %v", postings, complete, err)
	}
}
