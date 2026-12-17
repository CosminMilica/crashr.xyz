package unit_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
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

// posturiListPage is a list page of a window with its total, its cards and the page links the site shows: the first,
// the current one's neighbours and the last. A total below 0 leaves the total out.
func posturiListPage(query string, page, last, total int, cards ...string) string {
	links := []string{}
	for n := 1; n <= last; n++ {
		switch {
		case n == page:
			links = append(links, fmt.Sprintf(`<li><span aria-current="page" class="page-numbers current">%d</span></li>`, n))
		case n == 1 || n == last || n == page+1 || n == page-1:
			links = append(links, fmt.Sprintf(`<li><a class="page-numbers" href="/toate-posturile/?%s&#038;pg_page=%d">%d</a></li>`, query, n, n))
		}
	}
	if page < last {
		links = append(links, fmt.Sprintf(`<li><a class="next page-numbers" href="/toate-posturile/?%s&#038;pg_page=%d">»</a></li>`, query, page+1))
	}
	sub := ""
	if total >= 0 {
		sub = fmt.Sprintf(`<div class="pg-arc-sub">%d anunțuri — cele mai noi.</div>`, total)
	}
	return `<html><body><section class="pg-arc"><form class="pg-arc-filter"><select class="pg-arc-select" name="pg_city">
<option value="iasi">Iași</option></select>
<input id="pg-date-from" class="pg-arc-input" type="date" name="pg_date_from" value="2026-11-18"></form>
<div class="pg-arc-head"><div><h2 class="pg-arc-title">Anunțuri de angajare recente</h2>` + sub + `</div>
<a class="pg-arc-all" href="/toate-posturile/?` + query + `&#038;pg_page=1">Vezi toate posturile disponibile →</a></div>
<div class="pg-arc-grid">` + strings.Join(cards, "\n") + `</div>
<nav class="pg-arc-pagi" aria-label="Paginare joburi"><ul class='page-numbers'>` + strings.Join(links, "\n") + `</ul></nav>
</section></body></html>`
}

// posturiJobPage is a job's page as the site serves it, trimmed: its JobPosting, the head card, the announcement with
// its filing line, the contact card.
func posturiJobPage(id, title, kind, validThrough, filing string) string {
	return `<html><head><script type="application/ld+json">{"@context":"https://schema.org/","@type":"JobPosting","title":"` + title + `",
"description":"<p>Other text</p>","datePosted":"2026-11-25",
"identifier":{"@type":"PropertyValue","name":"Primăria Municipiului Iași","value":"` + id + `"},
"hiringOrganization":{"@type":"Organization","name":"Primăria Municipiului Iași","sameAs":"https://posturi.gov.ro/"},
"jobLocation":{"@type":"Place","address":{"@type":"PostalAddress","addressCountry":"RO","addressRegion":"Iași"}},
"directApply":false,"validThrough":"` + validThrough + `T23:59:59+03:00"}</script></head><body>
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
      <div class="pg-meta-line">Publicat pe 2026-11-25 &middot; Termen <strong class="pg-meta-deadline">` + validThrough + `</strong></div>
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
<td width="300">Publicare anunț</td>
<td width="234">25.11.2026</td>
</tr>
<tr>
` + filing + `
</tr>
<tr>
<td width="300">Proba scrisă</td>
<td width="234">18.12.2026</td>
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

// siteJob is a card the fake site lists on its ISO day.
type siteJob struct {
	day, href, place, institution, title, class string
}

// fakePosturi answers posturi.gov.ro's list by window, newest day first, the job pages in pages and the attached
// announcements in files. Each list request turns every day's order by turn places, as the site reorders jobs of the
// same day; extra is how many jobs more than it shows the total claims. asked records each list request as
// from..to/page, and opened every other path asked for.
type fakePosturi struct {
	jobs   []siteJob
	pages  map[string]string
	files  map[string][]byte
	turn   int
	extra  int
	asked  []string
	opened []string
}

func (f *fakePosturi) serve(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/toate-posturile/" {
			f.opened = append(f.opened, r.URL.Path)
		}
		if file, ok := f.files[r.URL.Path]; ok {
			w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
			_, _ = w.Write(file)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		if r.URL.Path != "/toate-posturile/" {
			page, ok := f.pages[r.URL.Path]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(page))
			return
		}
		q := r.URL.Query()
		from, to, page := q.Get("pg_date_from"), q.Get("pg_date_to"), 0
		_, _ = fmt.Sscan(q.Get("pg_page"), &page)
		f.asked = append(f.asked, fmt.Sprintf("%s..%s/%d", from, to, page))
		days := map[string][]siteJob{}
		for _, job := range f.jobs {
			if job.day >= from && job.day <= to {
				days[job.day] = append(days[job.day], job)
			}
		}
		order := []string{}
		for day := range days {
			order = append(order, day)
		}
		sort.Sort(sort.Reverse(sort.StringSlice(order)))
		listed := []siteJob{}
		for _, day := range order {
			jobs := days[day]
			shift := len(f.asked) * f.turn % len(jobs)
			listed = append(listed, append(jobs[shift:], jobs[:shift]...)...)
		}
		cards := []string{}
		for _, job := range listed[min(len(listed), (page-1)*12):min(len(listed), page*12)] {
			published, _ := time.Parse(time.DateOnly, job.day)
			cards = append(cards, posturiCard(job.href, job.place, job.institution, job.title, published.Format("02.01.2006"), job.class))
		}
		query := "pg_city=" + q.Get("pg_city") + "&#038;pg_date_from=" + from + "&#038;pg_date_to=" + to
		_, _ = w.Write([]byte(posturiListPage(query, page, (len(listed)+11)/12, len(listed)+f.extra, cards...)))
	}))
	t.Cleanup(server.Close)
	return server
}

// manyJobs is n IT jobs posted on day.
func manyJobs(day string, n int) []siteJob {
	jobs := []siteJob{}
	for i := range n {
		jobs = append(jobs, siteJob{day: day, href: fmt.Sprintf("https://posturi.gov.ro/joburi/informatician-%s-%d/", day, i), place: "Iași",
			institution: "Primăria Municipiului Iași", title: "Informatician"})
	}
	return jobs
}

// posturiServer answers Iași's list over yesterday and today, and the job pages.
func posturiServer(t *testing.T) (*httptest.Server, *fakePosturi) {
	t.Helper()
	site := "https://posturi.gov.ro/joburi/"
	f := &fakePosturi{jobs: []siteJob{
		{"2026-11-29", site + "contabil-sef/", "IAŞI, Iași", "Primăria Municipiului Iași", "CONTABIL ȘEF, GRAD IA", ""},
		{"2026-11-29", site + "sofer-microbuz-scolar-116/", "Iași", "Liceul Tehnologic &#8222;Petre P. Carp&#8221; Țibănești", "ȘOFER MICROBUZ ȘCOLAR", ""},
		{"2026-11-29", site + "expert-financiar/", "Pașcani · Iași", "Spitalul Municipal Pașcani", "Contabil debutant", ""},
		{"2026-11-28", "https://posturi.gov.ro/despre/", "Iași", "Elsewhere", "Not a job", ""},
		{"2026-11-28", site + "no-title/", "Iași", "Nobody", "", ""},
		{"2026-11-28", site + "missing/", "", "Universitatea Tehnică", "Inspector resurse umane", ""},
		{"2026-11-28", "https://posturi.gov.ro/?post_type=pg_job&#038;p=16458", "IAŞI, Iași", "Școala Gimnazială", "Contabil", " pg-card--cancelled"},
		{"2026-11-28", site + "economist-suspendat/", "Iași", "Școala Gimnazială", "(Anunțul a fost suspendat) Economist", ""},
		{"2026-11-10", site + "too-old/", "Iași", "Școala Gimnazială", "Economist", ""},
	}, pages: map[string]string{
		"/joburi/contabil-sef/": posturiJobPage("59648", "CONTABIL ȘEF", "Funcții de conducere", "2099-12-22",
			"<td width=\"300\">Depunere dosare</td>\n<td width=\"234\">26.11.2026 – 11.12.2026</td>"),
		"/joburi/expert-financiar/": posturiJobPage("59650", "Contabil debutant", "Funcții de execuție", "2026-12-16",
			"<td width=\"300\">Ultima zi de înscriere este</td>\n<td width=\"234\">28.11.2026</td>"),
		"/joburi/missing/": `<html><body><h1 class="pg-title">Inspector resurse umane</h1></body></html>`,
	}}
	return f.serve(t), f
}

// posturiNow is the clock the posturi tests read: 2026-11-29 12:00 UTC.
var posturiNow = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

// posturiReader reads the site from server on a stopped clock, recording the waits its pacing asks for instead of
// sleeping.
func posturiReader(server *httptest.Server) (*fetch.Reader, *[]time.Duration) {
	waits := []time.Duration{}
	var mu sync.Mutex
	now := posturiNow
	reader := fetch.New(fetch.Options{AllowLoopback: true, PagePause: time.Hour, Hosts: map[string]string{"posturi.gov.ro": server.URL},
		Now: func() time.Time { mu.Lock(); defer mu.Unlock(); return now },
		Sleep: func(_ context.Context, d time.Duration) error {
			mu.Lock()
			defer mu.Unlock()
			waits = append(waits, d)
			now = now.Add(d)
			return nil
		}})
	return reader, &waits
}

func TestPosturiListsTodayAndYesterdayInOnePage(t *testing.T) {
	server, site := posturiServer(t)
	reader, _ := posturiReader(server)
	postings, complete, err := reader.List(context.Background(), "posturi-gov", "iasi", importer.Romania)
	if err != nil || !complete {
		t.Fatalf("list: %v %v", complete, err)
	}
	same(t, site.asked, []string{"2026-11-28..2026-11-29/1"})
	ids := []string{}
	for _, p := range postings {
		ids = append(ids, fmt.Sprintf("%s:%v", p.ID, p.Closed))
	}
	same(t, ids, []string{"contabil-sef:false", "sofer-microbuz-scolar-116:false", "expert-financiar:false", "missing:false",
		"16458:true", "economist-suspendat:true"})

	first := postings[0]
	if first.URL != "https://posturi.gov.ro/joburi/contabil-sef/" || first.Employer != "Primăria Municipiului Iași" || first.Page.Company != first.Employer ||
		first.Page.Title != "Contabil șef, grad IA" || first.Page.City != "Iași" || first.Places[0] != "IAŞI, Iași" || !first.InCountry ||
		first.Page.Country != "Romania" || first.Page.WorkMode != "" || first.Page.ReadFrom != "page_text" ||
		first.PostedAt.Format(time.DateOnly) != "2026-11-29" || !first.NeedsDescribe() {
		t.Fatalf("posting: %+v", first)
	}
	same(t, postings[1].Employer, "Liceul Tehnologic „Petre P. Carp” Țibănești")
	same(t, []string{postings[1].Places[0], postings[1].Page.City}, []string{"Iași", "Iași"})
	same(t, []string{postings[2].Places[0], postings[2].Page.City, postings[2].Page.Title, postings[2].Page.Level},
		[]string{"Pașcani, Iași", "Pașcani", "Contabil debutant", "junior"})
	if cancelled := postings[4]; cancelled.URL != "https://posturi.gov.ro/?p=16458" || cancelled.NeedsDescribe() {
		t.Fatalf("a cancelled card: %+v", cancelled)
	}
}

func TestPosturiHalvesAWindowUntilEachFitsAPage(t *testing.T) {
	f := &fakePosturi{}
	for day, n := range map[string]int{"2026-11-26": 5, "2026-11-27": 4, "2026-11-28": 6, "2026-11-29": 2, "2026-11-25": 3} {
		f.jobs = append(f.jobs, manyJobs(day, n)...)
	}
	reader, waits := posturiReader(f.serve(t))
	postings, complete, err := reader.ListDays(context.Background(), "posturi-gov", "iasi", importer.Romania, 4)
	if err != nil || !complete || len(postings) != 17 {
		t.Fatalf("list: %d %v %v", len(postings), complete, err)
	}
	same(t, f.asked, []string{"2026-11-26..2026-11-29/1", "2026-11-26..2026-11-27/1", "2026-11-28..2026-11-29/1"})
	if len(*waits) != 2 || (*waits)[0] < 3*time.Second || (*waits)[1] > 3300*time.Millisecond {
		t.Fatalf("requests are 3 s apart, with a little jitter, whatever PagePause says: %v", *waits)
	}

	if _, _, err := reader.ListDays(context.Background(), "posturi-gov", "IS", importer.Romania, 4); err == nil {
		t.Fatal("a board that is not a county")
	}
	f.asked = nil
	if postings, _, err := reader.ListDays(context.Background(), "posturi-gov", "iasi", importer.Romania, 0); err != nil || len(postings) != 2 {
		t.Fatalf("at least today: %d %v", len(postings), err)
	}
	same(t, f.asked, []string{"2026-11-29..2026-11-29/1"})
}

func TestPosturiPagesABusyDayAgainUntilItsTotal(t *testing.T) {
	f := &fakePosturi{jobs: append(manyJobs("2026-11-29", 30), manyJobs("2026-11-28", 1)...), turn: 7}
	reader, _ := posturiReader(f.serve(t))
	postings, complete, err := reader.List(context.Background(), "posturi-gov", "bucuresti", importer.Romania)
	if err != nil || !complete || len(postings) != 31 {
		t.Fatalf("every job of the busy day once: %d %v %v (%v)", len(postings), complete, err, f.asked)
	}
	if f.asked[0] != "2026-11-28..2026-11-29/1" || f.asked[1] != "2026-11-28..2026-11-28/1" || f.asked[2] != "2026-11-29..2026-11-29/1" ||
		len(f.asked) <= 5 || len(f.asked) > 3+14 {
		t.Fatalf("the busy day is paged more than once, at most 5 passes: %v", f.asked)
	}

	f.asked, f.extra = nil, 1
	postings, complete, err = reader.ListDays(context.Background(), "posturi-gov", "bucuresti", importer.Romania, 1)
	if err != nil || complete || len(postings) != 30 || len(f.asked) != 15 {
		t.Fatalf("a day that never reaches its total stops after 5 passes, incomplete: %d %v %v %d", len(postings), complete, err, len(f.asked))
	}
}

func TestPosturiReadsAJobsPageAndClosesOnePastItsLastDayToApply(t *testing.T) {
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
		"Condiţii specifice:\n- studii superioare economice;\n- vechime în specialitate minimum 5 ani.\n"+
		"Publicare anunț 25.11.2026\nDepunere dosare 26.11.2026 – 11.12.2026\nProba scrisă 18.12.2026")
	same(t, strings.Contains(open.Page.Text, "resurse@primaria-iasi.ro") || strings.Contains(open.Page.Text, "Other text"), false)
	same(t, []string{open.ID, open.FormerID, open.Page.Title, open.Page.Level, open.PostedAt.Format(time.DateOnly)},
		[]string{"59648", "contabil-sef", "Contabil șef, grad IA", "lead", "2026-11-25"})
	same(t, open.Page.ClosesAt.UTC().Format(time.RFC3339), "2026-12-11T21:59:59Z")

	job, ok := importer.Job(importer.Board{Company: "Posturi.gov.ro", Platform: "posturi-gov", Board: "iasi"}, open)
	if !ok || job.Company != "Primăria Municipiului Iași" || job.City != "Iași" || job.Country != "Romania" || job.Domains[0] != "accounting" ||
		job.Origin != "posturi-gov" || job.ExternalID != "59648" || job.FormerID != "contabil-sef" || job.Board != "iasi" || !job.ClosesAt.Equal(*open.Page.ClosesAt) {
		t.Fatalf("job: %+v %v", job, ok)
	}

	closed := postings[2]
	if err := reader.Describe(ctx, &closed); !errors.Is(err, fetch.ErrClosed) || reason(t, err) != fetch.NoJobData {
		t.Fatalf("a job whose last day to apply passed is closed, though its competition goes on: %v", err)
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

// describeOne lists a site of one job and reads its page.
func describeOne(t *testing.T, card siteJob, page string) fetch.Posting {
	t.Helper()
	link := strings.TrimPrefix(card.href, "https://posturi.gov.ro")
	reader, _ := posturiReader((&fakePosturi{jobs: []siteJob{card}, pages: map[string]string{link: page}}).serve(t))
	listed, _, err := reader.List(context.Background(), "posturi-gov", "iasi", importer.Romania)
	if err != nil || len(listed) != 1 {
		t.Fatalf("list: %v %v", listed, err)
	}
	if err := reader.Describe(context.Background(), &listed[0]); err != nil {
		t.Fatalf("describe: %v", err)
	}
	return listed[0]
}

func TestPosturiReadsTheLastDayToApply(t *testing.T) {
	card := siteJob{"2026-11-29", "https://posturi.gov.ro/joburi/economist/", "Iași", "Primăria", "Economist", ""}
	for filing, want := range map[string]string{
		"<td>Depunere dosare</td>\n<td>26.11.2026 – 11.12.2026</td>":                           "2026-12-11",
		`<td>Data limită pentru depunerea dosarelor de concurs este 11.12.2026 ora 14:00</td>`: "2026-12-11",
		`<td>Dosarele se depun până la 3.12.2026</td>`:                                         "2026-12-03",
		`<td>Termenul în care se pot depune dosarele de concurs: 19-30 noiembrie 2026</td>`:    "2026-11-30",
		`<td>Ultima zi de înscriere este 02.12.2026, iar data limită este 05.12.2026</td>`:     "2026-12-02",
		`<td>Depunere dosare 20.11.2026</td><td>Data limită 31.02.2026</td>`:                   "2026-12-16",
		`<td>Depunere dosare 2027-01-10, după 10.01.2027</td>`:                                 "2026-12-16",
		`<td>Interviu</td><td>10.12.2026</td>`:                                                 "2026-12-16",
	} {
		posting := describeOne(t, card, posturiJobPage("1", "Economist", "Funcții de execuție", "2026-12-16", filing))
		if got := posting.Page.ClosesAt.In(time.FixedZone("EET", 7200)).Format(time.DateOnly); got != want {
			t.Errorf("%s: %s, want %s", filing, got, want)
		}
	}
}

func TestPosturiTakesTheCountyAndEmployerFromTheJobPageWhenTheCardHasNone(t *testing.T) {
	posting := describeOne(t, siteJob{"2026-11-29", "https://posturi.gov.ro/joburi/inspector/", "", "", "Inspector resurse umane", ""},
		posturiJobPage("59700", "Inspector resurse umane", "Funcții de execuție", "2099-12-16", ""))
	same(t, []string{posting.ID, posting.FormerID, posting.Page.Location, posting.Page.Company, posting.Places[len(posting.Places)-1]},
		[]string{"59700", "inspector", "Iași", "Primăria Municipiului Iași", "Iași"})
	same(t, posting.Page.ClosesAt.Format(time.RFC3339), "2099-12-16T23:59:59+02:00")
}

// The site writes validThrough at +03:00 all year; a deadline ends at midnight in Bucharest, in winter (+02:00) and in
// summer (+03:00) alike.
func TestPosturiDeadlinesEndAtMidnightInBucharestAllYear(t *testing.T) {
	card := siteJob{"2026-11-29", "https://posturi.gov.ro/joburi/economist/", "Iași", "Primăria", "Economist", ""}
	for validThrough, want := range map[string]string{"2099-01-20": "2099-01-20T23:59:59+02:00", "2099-07-20": "2099-07-20T23:59:59+03:00"} {
		posting := describeOne(t, card, posturiJobPage("1", "Economist", "Funcții de execuție", validThrough, ""))
		same(t, posting.Page.ClosesAt.Format(time.RFC3339), want)
	}
	for filing, want := range map[string]string{
		"<td>Ultima zi de înscriere este 10.01.2099</td>": "2099-01-10T23:59:59+02:00",
		"<td>Ultima zi de înscriere este 10.07.2099</td>": "2099-07-10T23:59:59+03:00",
	} {
		posting := describeOne(t, card, posturiJobPage("1", "Economist", "Funcții de execuție", "2099-07-20", filing))
		same(t, posting.Page.ClosesAt.Format(time.RFC3339), want)
	}
}

func TestPosturiReadsANumericIDAndFallsBackToTheDeadlineShown(t *testing.T) {
	page := posturiJobPage("X", "Economist", "Funcții de execuție", "2099-12-20", "")
	page = strings.Replace(page, `{"@type":"PropertyValue","name":"Primăria Municipiului Iași","value":"X"}`, `{"@type":"PropertyValue","value":59701}`, 1)
	page = strings.Replace(page, `"validThrough":"2099-12-20T23:59:59+03:00"`, `"validThrough":""`, 1)
	posting := describeOne(t, siteJob{"2026-11-29", "https://posturi.gov.ro/joburi/economist/", "Iași", "Primăria", "Economist", ""}, page)
	same(t, []string{posting.ID, posting.Page.ClosesAt.Format(time.RFC3339)}, []string{"59701", "2099-12-20T23:59:59+02:00"})
	sameDay := describeOne(t, siteJob{"2026-11-29", "https://posturi.gov.ro/joburi/economist/", "Iași", "Primăria", "Economist", ""},
		posturiJobPage("1", "Economist", "Funcții de execuție", "2026-12-16", "<td>Ultima zi de înscriere este 16.12.2026</td>"))
	same(t, sameDay.Page.ClosesAt.Format(time.RFC3339), "2026-12-16T23:59:59+02:00")

	server := greenhouseSite(t)
	reader := fetch.New(fetch.Options{AllowLoopback: true, Hosts: map[string]string{"boards-api.greenhouse.io": server.URL}})
	if postings, complete, err := reader.ListDays(context.Background(), "greenhouse", "northwind", importer.Romania, 2); err != nil || !complete || len(postings) != 1 {
		t.Fatalf("a platform that does not list by date lists every job: %v %v %v", postings, complete, err)
	}
}

func TestPosturiImportClosesByDeadlineAndCancellationNotByAbsence(t *testing.T) {
	server, site := posturiServer(t)
	store := &memoryImports{jobs: map[string]models.ImportedJob{}}
	board := importer.Board{Company: "Posturi.gov.ro", Platform: "posturi-gov", Board: "iasi"}
	reader, _ := posturiReader(server)
	im := importer.New(store, reader, []importer.Board{board}, nil, freeLock, time.Millisecond).WithClock(func() time.Time { return posturiNow })
	r := im.Import(context.Background(), board)
	if r.Err != nil || r.Listed != 7 || r.Kept != 1 || r.New != 1 || r.Unread != 2 || r.Partial || r.Closed != 3 {
		t.Fatalf("result: %+v", r)
	}
	if job, kept := store.jobs["59648"]; !kept || job.FormerID != "contabil-sef" || job.ClosesAt == nil || len(store.jobs) != 1 {
		t.Fatalf("jobs: %+v", store.jobs)
	}
	same(t, store.seen, []string{"missing", "https://posturi.gov.ro/joburi/missing/", "too-old", "https://posturi.gov.ro/joburi/too-old/"})
	same(t, store.ended, []string{"expert-financiar", "https://posturi.gov.ro/joburi/expert-financiar/", "16458", "https://posturi.gov.ro/?p=16458",
		"economist-suspendat", "https://posturi.gov.ro/joburi/economist-suspendat/"})
	if len(store.closed) != 0 || !store.backfilled["posturi-gov/iasi"] {
		t.Fatalf("nothing closes for missing from the list, and the board is backfilled: %v %v", store.closed, store.backfilled)
	}
	if site.asked[0] != "2026-10-16..2026-11-29/1" {
		t.Fatalf("the first run reads back 45 days: %v", site.asked)
	}

	site.asked = nil
	store.fresh = map[string]bool{"https://posturi.gov.ro/joburi/contabil-sef/": true}
	r = im.Import(context.Background(), board)
	if r.Err != nil || r.Kept != 1 || r.New != 0 || site.asked[0] != "2026-11-28..2026-11-29/1" {
		t.Fatalf("later runs read today and yesterday, and a job read lately by its link is not read again: %+v %v", r, site.asked)
	}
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

	for name, page := range map[string]string{
		"no jobs":                     posturiListPage("pg_city=olt", 1, 0, 0),
		"no total, no jobs":           posturiListPage("pg_city=olt", 1, 0, -1),
		"no total, one page of cards": posturiListPage("pg_city=olt", 1, 1, -1, posturiCard("https://posturi.gov.ro/joburi/a/", "Olt", "X", "Economist", "29.11.2026", "")),
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(page))
		}))
		reader = fetch.New(fetch.Options{AllowLoopback: true, Hosts: map[string]string{"posturi.gov.ro": server.URL}})
		if postings, complete, err := reader.List(context.Background(), "posturi-gov", "olt", importer.Romania); err != nil || !complete || len(postings) > 1 {
			t.Errorf("%s: %v %v %v", name, postings, complete, err)
		}
		server.Close()
	}

	noTotal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(posturiListPage("pg_city=olt", 1, 3, -1, posturiCard("https://posturi.gov.ro/joburi/a/", "Olt", "X", "Economist", "29.11.2026", ""))))
	}))
	t.Cleanup(noTotal.Close)
	reader = fetch.New(fetch.Options{AllowLoopback: true, Hosts: map[string]string{"posturi.gov.ro": noTotal.URL}})
	if _, _, err := reader.List(context.Background(), "posturi-gov", "olt", importer.Romania); reason(t, err) != fetch.NoJobData {
		t.Fatalf("a list of several pages without its total does not read: %v", err)
	}
}
