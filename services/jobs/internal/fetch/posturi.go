package fetch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"jobs/internal/extract"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"
)

// posturi.gov.ro, the Government's portal of public-sector vacancies, lists them a county at a time on
// /toate-posturile/?pg_city={county}&pg_page={n}, 12 cards a page, and each job has a page, /joburi/{slug}/, with the
// announcement and its deadline; its REST API is closed, so both are read from the HTML. A board is a county, by its
// slug (iasi); its jobs' employer is each job's institution, and a cancelled job's card is skipped. The site blocks
// a fast reader, so its requests go one at a time, PosturiPause apart, and stop for the run after failures (guard).
const (
	posturiSite = "https://posturi.gov.ro"
	posturiPage = 12
	// maxPosturiJobs bounds one county's list: Bucharest, the largest, lists about 500.
	maxPosturiJobs = 3000
)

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
	posturiDate     = regexp.MustCompile(`\d{2}\.\d{2}\.\d{4}`)
	posturiPageLink = regexp.MustCompile(`[?&]pg_page=(\d+)`)
	debutant        = regexp.MustCompile(`(?:^|[^\p{L}])debutant`)
	posturiGrade    = regexp.MustCompile(`^(?:I{1,3}|IV|VI{0,3}|I[AB])$`)
)

func (r *Reader) posturiList(ctx context.Context, county string, _ Country) (postings []Posting, complete bool, err error) {
	postings = []Posting{}
	for page := 1; ; page++ {
		if (page-1)*posturiPage >= maxPosturiJobs {
			return postings, false, nil
		}
		target := &url.URL{Scheme: "https", Host: "posturi.gov.ro", Path: "/toate-posturile/",
			RawQuery: url.Values{"pg_city": {county}, "pg_page": {strconv.Itoa(page)}}.Encode()}
		body, err := r.polite(ctx, &r.posturi, r.opts.PosturiPause, target)
		if err != nil {
			return nil, false, err
		}
		listed, cards, last, err := posturiCards(body)
		if err != nil {
			return nil, false, fail(NoJobData, err)
		}
		postings = append(postings, listed...)
		if cards == 0 || page >= last {
			return postings, true, nil
		}
	}
}

// posturiCards reads a list page: the postings of its cards but the cancelled ones, how many cards it has, and the
// last page its page links name.
func posturiCards(page []byte) (postings []Posting, cards, last int, err error) {
	root, err := xhtml.Parse(bytes.NewReader(page))
	if err != nil {
		return nil, 0, 0, err
	}
	postings = []Posting{}
	walk(root, func(n *xhtml.Node) bool {
		if n.Type != xhtml.ElementNode {
			return true
		}
		switch {
		case n.Data == "a" && hasClass(n, "pg-card"):
			cards++
			if posting, ok := posturiCard(n); ok && !hasClass(n, "pg-card--cancelled") {
				postings = append(postings, posting)
			}
			return false
		case hasClass(n, "page-numbers"):
			if m := posturiPageLink.FindStringSubmatch(attr(n, "href")); m != nil {
				number, _ := strconv.Atoi(m[1])
				last = max(last, number)
			} else if number, err := strconv.Atoi(strings.TrimSpace(nodeText(n))); err == nil {
				last = max(last, number)
			}
		}
		return true
	})
	return postings, cards, last, nil
}

func posturiCard(card *xhtml.Node) (Posting, bool) {
	link, err := url.Parse(attr(card, "href"))
	if err != nil {
		return Posting{}, false
	}
	parts := strings.Split(strings.Trim(link.Path, "/"), "/")
	if len(parts) != 2 || parts[0] != "joburi" || parts[1] == "" {
		return Posting{}, false
	}
	fields := classTexts(card, "pg-card-city", "pg-card-inst", "pg-card-h", "pg-card-published")
	title := fields["pg-card-h"]
	if title == "" {
		return Posting{}, false
	}
	var posted *time.Time
	if at, err := time.Parse("02.01.2006", posturiDate.FindString(fields["pg-card-published"])); err == nil {
		posted = &at
	}
	place, city := posturiPlace(fields["pg-card-city"])
	id := parts[1]
	posting := Posting{ID: id, URL: posturiSite + "/joburi/" + id + "/", PostedAt: posted, Places: []string{place}, InCountry: true,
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

// posturiLevel is a debutant's post junior and a management post (Funcții de conducere) lead.
func posturiLevel(title, kind string) string {
	switch {
	case debutant.MatchString(extract.Fold(title)):
		return "junior"
	case strings.Contains(extract.Fold(kind), "conducere"):
		return "lead"
	}
	return ""
}

// posturiJob reads one job's page: the announcement under "Despre acest post", and its kind of post for the level. A
// job whose deadline is before today fails with ErrClosed.
func (r *Reader) posturiJob(ctx context.Context, link string, listed Page) (*Page, []string, *time.Time, error) {
	target, err := url.Parse(link)
	if err != nil {
		return nil, nil, nil, fail(FetchFailed, err)
	}
	body, err := r.polite(ctx, &r.posturi, r.opts.PosturiPause, target)
	if err != nil {
		return nil, nil, nil, err
	}
	job, err := posturiJobPage(body)
	if err != nil || job.Text == "" {
		return nil, nil, nil, fail(NoJobData, firstError(err, errNoSuchJob))
	}
	if job.Deadline != nil && r.opts.Now().After(job.Deadline.AddDate(0, 0, 1)) {
		return nil, nil, nil, fail(NoJobData, ErrClosed)
	}
	page := listed
	page.Text = job.Text
	page.Level = extract.FirstOf(posturiLevel(listed.Title, job.Kind), listed.Level)
	return &page, nil, nil, nil
}

// posturiAd is what a job's page says: the announcement as lines, the kind of post and the deadline.
type posturiAd struct {
	Text     string
	Kind     string
	Deadline *time.Time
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
		case hasClass(n, "pg-meta-deadline"):
			if at, err := time.Parse(time.DateOnly, strings.TrimSpace(nodeText(n))); err == nil {
				job.Deadline = &at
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
