package fetch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"jobs/internal/extract"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	xhtml "golang.org/x/net/html"
)

// posturi.gov.ro, the Government's portal of public-sector vacancies, lists them a county at a time on
// /toate-posturile/?pg_city={county}&pg_date_from={day}&pg_date_to={day}&pg_page={n}, 12 cards a page, in a random
// order among the jobs of one day, so paging repeats and skips jobs. A list is read by windows of days: a window of 12
// jobs or fewer is one page, a larger one is halved, and a single day still larger is paged again until its cards
// reach the total the page shows. Each job has a page, /joburi/{slug}/, with the announcement and a JobPosting whose
// identifier, the WordPress post id, is the job's key; its REST API is closed, so both are read from the HTML. A board
// is a county, by its slug (iasi); its jobs' employer is each job's institution. The site blocks a fast reader, so its
// requests go PosturiPause apart and stop for the run after failures (guard).
const (
	posturiSite = "https://posturi.gov.ro"
	posturiPage = 12
	// PosturiRecent is how many days a list reads unless asked for more: today and yesterday.
	PosturiRecent = 2
	// posturiPasses bounds the passes over the pages of a single day.
	posturiPasses = 5
)

// posturiZone is Romania's time, the site's days; time/tzdata carries the zone, since the image has no time zone data.
var posturiZone = mustZone("Europe/Bucharest")

func mustZone(name string) *time.Location {
	zone, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return zone
}

// ErrClosed is a job whose deadline has passed: the deadline is only on the job's page, so Describe fails with it and
// the importer neither keeps nor marks the job seen, and the job closes.
var ErrClosed = errors.New("the job's deadline has passed")

var posturiCounties = strings.Fields(`alba arad arges bacau bihor bistrita-nasaud botosani braila brasov bucuresti buzau
	calarasi caras-severin cluj constanta covasna dambovita dolj galati giurgiu gorj harghita hunedoara ialomita iasi
	ilfov maramures mehedinti mures neamt olt prahova salaj satu-mare sibiu suceava teleorman timis tulcea valcea vaslui
	vrancea`)

func posturiCheck(board string) error {
	if !slices.Contains(posturiCounties, board) {
		return fmt.Errorf("a posturi-gov board is a county slug such as iasi, got %q", board)
	}
	return nil
}

var (
	posturiDate      = regexp.MustCompile(`\d{2}\.\d{2}\.\d{4}`)
	posturiPageLink  = regexp.MustCompile(`[?&]pg_page=(\d+)`)
	posturiTotal     = regexp.MustCompile(`(\d+)\s+anun`)
	posturiSuspended = regexp.MustCompile(`^\(?\s*anuntul a fost suspendat`)
	posturiGrade     = regexp.MustCompile(`^(?:I{1,3}|IV|VI{0,3}|I[AB])$`)
)

// ListDays is List over the jobs posted in the last days days, today included, on posturi-gov, whose list reads by
// date; the other platforms list every job.
func (r *Reader) ListDays(ctx context.Context, platform, board string, country Country, days int) ([]Posting, bool, error) {
	if platform != "posturi-gov" {
		return r.List(ctx, platform, board, country)
	}
	if err := posturiCheck(board); err != nil {
		return nil, false, err
	}
	return r.posturiDays(ctx, board, max(days, 1))
}

func (r *Reader) posturiList(ctx context.Context, county string, _ Country) ([]Posting, bool, error) {
	return r.posturiDays(ctx, county, PosturiRecent)
}

// posturiDays reads the jobs a county posted in the last days days; complete is false when a day's cards did not reach
// its total within posturiPasses passes.
func (r *Reader) posturiDays(ctx context.Context, county string, days int) ([]Posting, bool, error) {
	y, m, d := r.opts.Now().In(posturiZone).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, posturiZone)
	l := &posturiLister{r: r, county: county, seen: map[string]bool{}, postings: []Posting{}, complete: true}
	if err := l.window(ctx, today.AddDate(0, 0, 1-days), today); err != nil {
		return nil, false, err
	}
	return l.postings, l.complete, nil
}

// posturiLister gathers a county's postings across windows, each once.
type posturiLister struct {
	r        *Reader
	county   string
	seen     map[string]bool
	postings []Posting
	complete bool
}

// window reads the days from to to: one page when they hold 12 jobs or fewer, else each half, down to a single day.
func (l *posturiLister) window(ctx context.Context, from, to time.Time) error {
	first, err := l.page(ctx, from, to, 1)
	switch {
	case err != nil:
		return err
	case first.total <= posturiPage:
		l.add(first, nil)
		return nil
	case from.Before(to):
		mid := from.AddDate(0, 0, int(to.Sub(from).Hours()/24)/2)
		if err := l.window(ctx, from, mid); err != nil {
			return err
		}
		return l.window(ctx, mid.AddDate(0, 0, 1), to)
	}
	return l.day(ctx, from, first)
}

// day pages a single day again until its unique cards reach the total the page shows, at most posturiPasses passes.
func (l *posturiLister) day(ctx context.Context, day time.Time, first posturiListing) error {
	cards := map[string]bool{}
	l.add(first, cards)
	pages := (first.total + posturiPage - 1) / posturiPage
	for pass := 1; pass <= posturiPasses; pass++ {
		for page := 1; page <= pages && len(cards) < first.total; page++ {
			if pass == 1 && page == 1 {
				continue
			}
			listing, err := l.page(ctx, day, day, page)
			if err != nil {
				return err
			}
			l.add(listing, cards)
		}
	}
	l.complete = l.complete && len(cards) >= first.total
	return nil
}

func (l *posturiLister) add(listing posturiListing, cards map[string]bool) {
	for _, key := range listing.cards {
		if cards != nil {
			cards[key] = true
		}
	}
	for _, posting := range listing.postings {
		if !l.seen[posting.URL] {
			l.seen[posting.URL] = true
			l.postings = append(l.postings, posting)
		}
	}
}

func (l *posturiLister) page(ctx context.Context, from, to time.Time, page int) (posturiListing, error) {
	target := &url.URL{Scheme: "https", Host: "posturi.gov.ro", Path: "/toate-posturile/", RawQuery: url.Values{
		"pg_city": {l.county}, "pg_date_from": {from.Format(time.DateOnly)}, "pg_date_to": {to.Format(time.DateOnly)},
		"pg_page": {strconv.Itoa(page)}}.Encode()}
	body, err := l.r.polite(ctx, &l.r.posturi, l.r.opts.PosturiPause, target, l.r.opts.MaxBytes)
	if err != nil {
		return posturiListing{}, err
	}
	listing, err := posturiCards(body)
	if err != nil {
		return posturiListing{}, fail(NoJobData, err)
	}
	return listing, nil
}

// posturiListing is a list page: the postings of its cards, every card's link, and the total of the window it shows.
type posturiListing struct {
	postings []Posting
	cards    []string
	total    int
}

var errNoTotal = errors.New("the list shows no total")

// posturiCards reads a list page. A page without its total ("40 anunțuri") holds every job of its window only when it
// links no further page.
func posturiCards(page []byte) (posturiListing, error) {
	root, err := xhtml.Parse(bytes.NewReader(page))
	if err != nil {
		return posturiListing{}, err
	}
	listing := posturiListing{postings: []Posting{}, cards: []string{}, total: -1}
	last := 0
	walk(root, func(n *xhtml.Node) bool {
		if n.Type != xhtml.ElementNode {
			return true
		}
		switch {
		case n.Data == "a" && hasClass(n, "pg-card"):
			listing.cards = append(listing.cards, attr(n, "href"))
			if posting, ok := posturiCard(n); ok {
				listing.postings = append(listing.postings, posting)
			}
			return false
		case hasClass(n, "pg-arc-sub"):
			if m := posturiTotal.FindStringSubmatch(nodeText(n)); m != nil {
				listing.total, _ = strconv.Atoi(m[1])
			}
		case hasClass(n, "page-numbers"):
			if m := posturiPageLink.FindStringSubmatch(attr(n, "href")); m != nil {
				number, _ := strconv.Atoi(m[1])
				last = max(last, number)
			}
		}
		return true
	})
	if listing.total < 0 {
		if last > 1 {
			return posturiListing{}, errNoTotal
		}
		listing.total = len(listing.cards)
	}
	return listing, nil
}

// posturiCard reads a card. A cancelled card links to its post id (/?post_type=pg_job&p={id}) and a suspended one's
// title starts "(Anunțul a fost suspendat)": both are Closed, with nothing to describe.
func posturiCard(card *xhtml.Node) (Posting, bool) {
	link, err := url.Parse(attr(card, "href"))
	if err != nil {
		return Posting{}, false
	}
	id, address := "", ""
	if parts := strings.Split(strings.Trim(link.Path, "/"), "/"); len(parts) == 2 && parts[0] == "joburi" && parts[1] != "" {
		id, address = parts[1], posturiSite+"/joburi/"+parts[1]+"/"
	} else if post := link.Query().Get("p"); post != "" && strings.Trim(post, "0123456789") == "" {
		id, address = post, posturiSite+"/?p="+post
	} else {
		return Posting{}, false
	}
	fields := classTexts(card, "pg-card-city", "pg-card-inst", "pg-card-h", "pg-card-published")
	title := fields["pg-card-h"]
	if hasClass(card, "pg-card--cancelled") || posturiSuspended.MatchString(extract.Fold(title)) {
		return Posting{ID: id, URL: address, Closed: true, InCountry: true, Page: Page{Title: title}}, true
	}
	if title == "" {
		return Posting{}, false
	}
	var posted *time.Time
	if at, err := time.Parse("02.01.2006", posturiDate.FindString(fields["pg-card-published"])); err == nil {
		posted = &at
	}
	place, city := posturiPlace(fields["pg-card-city"])
	posting := Posting{ID: id, URL: address, PostedAt: posted, Places: []string{place}, InCountry: true,
		Employer: fields["pg-card-inst"],
		Page: Page{Title: posturiTitle(title), Company: fields["pg-card-inst"], Location: place, City: city, Country: "Romania",
			Level: posturiLevel(title, ""), ReadFrom: "page_text"}}
	posting.describe = func(ctx context.Context, r *Reader) (*Page, []string, *time.Time, error) {
		return r.posturiJob(ctx, posting.URL, posting.Page)
	}
	return posting, true
}

// classTexts is the text of the first element under n of each class, its spaces collapsed; a title attribute wins.
func classTexts(n *xhtml.Node, classes ...string) map[string]string {
	found := map[string]string{}
	walk(n, func(node *xhtml.Node) bool {
		if node.Type != xhtml.ElementNode {
			return true
		}
		for _, class := range classes {
			if _, done := found[class]; !done && hasClass(node, class) {
				found[class] = strings.Join(strings.Fields(extract.FirstOf(attr(node, "title"), nodeText(node))), " ")
			}
		}
		return true
	})
	return found
}

// posturiPlace reads a card's place, "CURTEA DE ARGEŞ, Argeș", "Pitești · Argeș" or the county alone, as the place a
// job keeps and its city: the canonical name where it is a known city, else the locality, else the county.
func posturiPlace(value string) (place, city string) {
	parts := []string{}
	for _, part := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == '·' }) {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	switch len(parts) {
	case 0:
		return "", ""
	case 1:
		return parts[0], extract.FirstOf(extract.CityName(parts[0]), parts[0])
	}
	locality, county := parts[0], parts[len(parts)-1]
	return locality + ", " + county, extract.FirstOf(extract.CityName(locality), locality, county)
}

// posturiTitle writes a title in capitals the way a title reads, its grades (II, IA) kept; a title in mixed case stays.
func posturiTitle(title string) string {
	if title != strings.ToUpper(title) {
		return title
	}
	words := strings.Fields(sentenceCase(title))
	for i, word := range words[1:] {
		if posturiGrade.MatchString(strings.ToUpper(strings.Trim(word, ",.;:()"))) {
			words[i+1] = strings.ToUpper(word)
		}
	}
	return strings.Join(words, " ")
}

// posturiLevel is a management post's (Funcții de conducere) lead, else what its grade means (extract.PublicLevel).
func posturiLevel(title, kind string) string {
	if strings.Contains(extract.Fold(kind), "conducere") {
		return "lead"
	}
	return extract.PublicLevel(title)
}

// posturiJob reads one job's page: the announcement under "Despre acest post", its kind of post for the level, and its
// JobPosting: the post id, the posting date, the employer and county, and the deadline. A job whose last day to apply
// has passed fails with ErrClosed.
func (r *Reader) posturiJob(ctx context.Context, link string, listed Page) (*Page, []string, *time.Time, error) {
	target, err := url.Parse(link)
	if err != nil {
		return nil, nil, nil, fail(FetchFailed, err)
	}
	body, err := r.polite(ctx, &r.posturi, r.opts.PosturiPause, target, r.opts.MaxBytes)
	if err != nil {
		return nil, nil, nil, err
	}
	job, err := posturiJobPage(body)
	if err != nil || job.Text == "" {
		return nil, nil, nil, fail(NoJobData, firstError(err, errNoSuchJob))
	}
	closes := job.closesAt()
	if closes != nil && r.opts.Now().After(*closes) {
		return nil, nil, nil, fail(NoJobData, ErrClosed)
	}
	page := listed
	page.Text, page.ID, page.ClosesAt, page.attachment = job.Text, job.ID, closes, job.Attachment
	page.Company = extract.FirstOf(listed.Company, job.Employer)
	page.Level = extract.FirstOf(posturiLevel(listed.Title, job.Kind), listed.Level)
	var places []string
	if listed.Location == "" && job.Region != "" {
		page.Location, places = job.Region, []string{job.Region}
	}
	return &page, places, job.Posted, nil
}

// posturiAd is what a job's page says: the announcement as lines, the kind of post, the deadline it shows ("Termen",
// the end of the competition), the announcement it attaches as a .docx, and its JobPosting's fields.
type posturiAd struct {
	Text         string
	Attachment   string
	Kind         string
	Deadline     *time.Time
	ID           string
	Posted       *time.Time
	ValidThrough *time.Time
	Employer     string
	Region       string
}

// posturiJobPage reads a job's page.
func posturiJobPage(page []byte) (posturiAd, error) {
	root, err := xhtml.Parse(bytes.NewReader(page))
	if err != nil {
		return posturiAd{}, err
	}
	job := posturiAd{}
	walk(root, func(n *xhtml.Node) bool {
		if n.Type != xhtml.ElementNode {
			return true
		}
		switch {
		case n.Data == "script" && strings.EqualFold(strings.TrimSpace(attr(n, "type")), "application/ld+json"):
			var data any
			if n.FirstChild != nil && json.Unmarshal([]byte(n.FirstChild.Data), &data) == nil {
				if p := posting(data); p != nil {
					job.readPosting(p)
				}
			}
			return false
		case n.Data == "a" && hasClass(n, "pg-btn-pill"):
			if link, err := url.Parse(attr(n, "href")); err == nil && link.Host == "posturi.gov.ro" &&
				strings.HasPrefix(link.Path, "/wp-content/uploads/") && strings.HasSuffix(strings.ToLower(link.Path), ".docx") {
				job.Attachment = link.String()
			}
		case hasClass(n, "pg-meta-deadline"):
			if at, err := time.ParseInLocation(time.DateOnly, strings.TrimSpace(nodeText(n)), posturiZone); err == nil {
				job.Deadline = endOfDay(at)
			}
		case hasClass(n, "pg-pill") && strings.HasPrefix(extract.Fold(strings.TrimSpace(nodeText(n))), "functii de"):
			job.Kind = strings.TrimSpace(nodeText(n))
		case hasClass(n, "pg-jobcard") && classTexts(n, "pg-card-label")["pg-card-label"] == "Despre acest post":
			walk(n, func(prose *xhtml.Node) bool {
				if prose.Type == xhtml.ElementNode && hasClass(prose, "pg-prose") {
					job.Text = strings.Join(lines(prose, false), "\n")
					return false
				}
				return true
			})
			return false
		}
		return true
	})
	return job, nil
}

func (job *posturiAd) readPosting(p map[string]any) {
	switch id := p["identifier"].(type) {
	case map[string]any:
		switch value := id["value"].(type) {
		case string:
			job.ID = strings.TrimSpace(value)
		case float64:
			job.ID = strconv.FormatFloat(value, 'f', -1, 64)
		}
	case string:
		job.ID = strings.TrimSpace(id)
	}
	if at, err := time.Parse(time.DateOnly, text(p["datePosted"])); err == nil {
		job.Posted = &at
	}
	if at, err := time.Parse(time.RFC3339, text(p["validThrough"])); err == nil {
		job.ValidThrough = endOfDay(at)
	}
	job.Employer = fromPosting(p).Company
	if address := firstAddress(p["jobLocation"]); address != nil {
		job.Region = text(address["addressRegion"])
	}
}

// closesAt is the end of the last day to apply: from the announcement, else validThrough, else the deadline shown.
func (job posturiAd) closesAt() *time.Time {
	if day := applyBy(job.Text, job.Posted, job.ValidThrough); day != nil {
		return day
	}
	if job.ValidThrough != nil {
		return job.ValidThrough
	}
	return job.Deadline
}

var (
	applyPhrase = regexp.MustCompile(`ultima zi de (?:inscriere|depunere)|data limita|depunere(?:a)? dosare(?:lor)?|se depun|` +
		`termen(?:ul)? (?:in care se pot depune|de depunere|limita)`)
	applyDate = regexp.MustCompile(`(\d{1,2})\s*[./]\s*(\d{1,2})\s*[./]\s*(\d{4})|(\d{1,2})\s+(ianuarie|februarie|martie|aprilie|mai|` +
		`iunie|iulie|august|septembrie|octombrie|noiembrie|decembrie)\s+(\d{4})`)
	applyRange = regexp.MustCompile(`^\s*(?:[-–—]|pana la|si)\s*`)
	months     = strings.Fields("ianuarie februarie martie aprilie mai iunie iulie august septembrie octombrie noiembrie decembrie")
)

// applyReach is how far after a phrase such as "depunere dosare" its date may be.
const applyReach = 120

// applyBy reads the last day to apply from an announcement: the first date after "ultima zi de înscriere", "data
// limită", "depunere dosare", "se depun" or "termenul de depunere", the end of a range ("26.11.2026 – 11.12.2026",
// "până la"). Of several, the earliest between the posting date and validThrough's day wins; nil when there is none.
func applyBy(announcement string, posted, validThrough *time.Time) *time.Time {
	folded := extract.Fold(announcement)
	var best *time.Time
	for _, phrase := range applyPhrase.FindAllStringIndex(folded, -1) {
		after := folded[phrase[1]:min(len(folded), phrase[1]+applyReach)]
		m := applyDate.FindStringSubmatchIndex(after)
		if m == nil {
			continue
		}
		day, end := dateOf(after, m), m[1]
		if next := applyRange.FindStringIndex(after[end:]); next != nil {
			if second := applyDate.FindStringSubmatchIndex(after[end+next[1]:]); second != nil && second[0] == 0 {
				day = dateOf(after[end+next[1]:], second)
			}
		}
		switch {
		case day == nil, posted != nil && day.Before(*posted), validThrough != nil && day.After(*validThrough):
		case best == nil || day.Before(*best):
			best = day
		}
	}
	return best
}

// dateOf is the end of the day an applyDate match names, or nil.
func dateOf(s string, m []int) *time.Time {
	group := func(i int) string {
		if m[2*i] < 0 {
			return ""
		}
		return s[m[2*i]:m[2*i+1]]
	}
	day, month, year := group(1), group(2), group(3)
	if day == "" {
		day, month, year = group(4), strconv.Itoa(slices.Index(months, group(5))+1), group(6)
	}
	d, _ := strconv.Atoi(day)
	mo, _ := strconv.Atoi(month)
	y, _ := strconv.Atoi(year)
	at := time.Date(y, time.Month(mo), d, 0, 0, 0, 0, posturiZone)
	if at.Day() != d || int(at.Month()) != mo {
		return nil
	}
	return endOfDay(at)
}

func endOfDay(day time.Time) *time.Time {
	end := time.Date(day.Year(), day.Month(), day.Day(), 23, 59, 59, 0, posturiZone)
	return &end
}
