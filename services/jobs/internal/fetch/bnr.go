package fetch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"jobs/internal/extract"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"
)

// Banca Națională a României lists its vacancies on www.bnr.ro/3025-posturi-vacante, a page whose content the site
// loads with POST /blocks (bid=3974, currentSlug=3025-posturi-vacante): a row a job with its function, directorate,
// service, town and last day to apply, and a link to its page, /{id}-{date}-{slug}. A job's page loads its ad the same
// way, by the block id the page names. The list keeps a job after its last day, so a job closes when that day passes;
// the list is one page, so a job it no longer shows closes too. There is one board, bnr.
const (
	bnrBoard    = "bnr"
	bnrEmployer = "Banca Națională a României"
	bnrSite     = "https://www.bnr.ro"
)

func bnrCheck(board string) error {
	if board != bnrBoard {
		return fmt.Errorf("the bnr board is %q, got %q", bnrBoard, board)
	}
	return nil
}

var (
	bnrLink    = regexp.MustCompile(`^/?(\d+)-(?:(\d{4}-\d{2}-\d{2})-)?`)
	errNoBlock = errors.New("the page names no block")
)

// bnrBlock reads one block of the site, as its pages load it.
func (r *Reader) bnrBlock(ctx context.Context, block, slug string) ([]byte, error) {
	form := url.Values{"bid": {block}, "currentSlug": {slug}}.Encode()
	body, _, err := r.guarded(ctx, &r.bnr, r.opts.PosturiPause, request{method: http.MethodPost,
		target: &url.URL{Scheme: "https", Host: "www.bnr.ro", Path: "/blocks"}, body: []byte(form),
		kind: "application/x-www-form-urlencoded", limit: r.opts.MaxBytes, media: []string{"text/html"}})
	return body, err
}

func (r *Reader) bnrList(ctx context.Context, _ string, _ Country) ([]Posting, bool, error) {
	body, err := r.bnrBlock(ctx, "3974", "3025-posturi-vacante")
	if err != nil {
		return nil, false, err
	}
	postings, complete := bnrRows(body, r.opts.Now())
	return postings, complete, nil
}

// bnrRows reads the list's rows; complete is false when the list says it has more than one page.
func bnrRows(block []byte, now time.Time) ([]Posting, bool) {
	root, _ := xhtml.Parse(bytes.NewReader(block))
	postings, complete := []Posting{}, true
	walk(root, func(n *xhtml.Node) bool {
		switch {
		case n.Type != xhtml.ElementNode:
		case hasClass(n, "row-vpost"):
			if posting, ok := bnrRow(n, now); ok {
				postings = append(postings, posting)
			}
			return false
		case hasClass(n, "pagination-controls"):
			pages, err := strconv.Atoi(attr(n, "data-total-pages"))
			complete = err == nil && pages <= 1
		}
		return true
	})
	return postings, complete
}

// bnrRow reads a row: its columns' paragraphs are the function; the directorate, the service and the town; the number
// of posts; the last day to apply. A job whose last day has passed is Closed.
func bnrRow(row *xhtml.Node, now time.Time) (Posting, bool) {
	columns, link := [][]string{}, ""
	walk(row, func(n *xhtml.Node) bool {
		if n.Type != xhtml.ElementNode || !strings.HasPrefix(attr(n, "class"), "col-") {
			return true
		}
		paragraphs := []string{}
		walk(n, func(p *xhtml.Node) bool {
			switch {
			case p.Type != xhtml.ElementNode:
			case p.Data == "a" && link == "":
				link = attr(p, "href")
			case p.Data == "p":
				paragraphs = append(paragraphs, strings.Join(strings.Fields(nodeText(p)), " "))
				return false
			}
			return true
		})
		columns = append(columns, paragraphs)
		return false
	})
	address, err := url.Parse(link)
	if err != nil || len(columns) < 2 || len(columns[0]) == 0 || columns[0][0] == "" || len(columns[1]) == 0 {
		return Posting{}, false
	}
	m := bnrLink.FindStringSubmatch(strings.TrimPrefix(address.EscapedPath(), "/"))
	if m == nil {
		return Posting{}, false
	}
	id, link := m[1], bnrSite+"/"+strings.TrimPrefix(address.EscapedPath(), "/")
	unit, town := columns[1][0], columns[1][len(columns[1])-1]
	if service := strings.Join(columns[1][1:max(1, len(columns[1])-1)], " "); service != "" {
		unit += ", " + service
	}
	title := columns[0][0] + " la " + unit
	var closes *time.Time
	for _, column := range columns[2:] {
		if at, err := time.ParseInLocation("02.01.2006", posturiDate.FindString(strings.Join(column, " ")), posturiZone); err == nil {
			closes = endOfDay(at)
		}
	}
	if closes != nil && now.After(*closes) {
		return Posting{ID: id, URL: link, Closed: true, InCountry: true, Page: Page{Title: title}}, true
	}
	var posted *time.Time
	if at, err := time.Parse(time.DateOnly, m[2]); err == nil {
		posted = &at
	}
	posting := Posting{ID: id, URL: link, PostedAt: posted, Places: []string{town}, InCountry: true, Employer: bnrEmployer,
		Page: Page{Title: title, Company: bnrEmployer, Location: town, City: extract.CityName(town), Country: "Romania",
			ClosesAt: closes, ReadFrom: "page_text"}}
	posting.describe = func(ctx context.Context, r *Reader) (*Page, []string, *time.Time, error) {
		return r.bnrJob(ctx, posting.URL, posting.Page)
	}
	return posting, true
}

// bnrJob reads a job's ad: its page names the block that holds it, whose body-pv is the ad.
func (r *Reader) bnrJob(ctx context.Context, link string, listed Page) (*Page, []string, *time.Time, error) {
	target, err := url.Parse(link)
	if err != nil {
		return nil, nil, nil, fail(FetchFailed, err)
	}
	body, err := r.polite(ctx, &r.bnr, r.opts.PosturiPause, target, r.opts.MaxBytes)
	if err != nil {
		return nil, nil, nil, err
	}
	block := ""
	page, _ := xhtml.Parse(bytes.NewReader(body))
	walk(page, func(n *xhtml.Node) bool {
		if block == "" && n.Type == xhtml.ElementNode && hasClass(n, "block-wrapper") {
			block = attr(n, "id")
		}
		return block == ""
	})
	if block == "" || strings.Trim(block, "0123456789") != "" {
		return nil, nil, nil, fail(NoJobData, errNoBlock)
	}
	ad, err := r.bnrBlock(ctx, block, strings.TrimPrefix(target.EscapedPath(), "/"))
	if err != nil {
		return nil, nil, nil, err
	}
	adLines := []string{}
	root, _ := xhtml.Parse(bytes.NewReader(ad))
	walk(root, func(n *xhtml.Node) bool {
		if n.Type == xhtml.ElementNode && hasClass(n, "body-pv") {
			adLines = append(adLines, lines(n, false)...)
			return false
		}
		return true
	})
	if len(adLines) == 0 {
		return nil, nil, nil, fail(NoJobData, errNoSuchJob)
	}
	job := listed
	job.Text = strings.Join(adLines, "\n")
	return &job, nil, nil, nil
}
