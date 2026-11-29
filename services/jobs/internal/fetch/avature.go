package fetch

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// Avature hosts a company's career site on the company's own domain: <portal>/SearchJobs/?search=<text> lists the
// jobs a search finds, 15 a page by jobOffset, each with its title, a link to <portal>/JobDetail/<slug>/<id> and its
// country; a job's page has a JobPosting with its title and posting date only, its ad in the page and its cities in a
// "City" field. The board is the portal: the host and path before /SearchJobs ("careers.unicredit.eu/en_GB/jobsuche").
// The list searches for the country's name, which finds the jobs in it.
const avaturePage = 15

func avatureCheck(board string) error {
	host, portal, _ := strings.Cut(board, "/")
	if !strings.Contains(host, ".") || portal == "" || strings.HasSuffix(portal, "/") || strings.ContainsAny(board, "?#: ") {
		return fmt.Errorf("an avature board is a host and the path before /SearchJobs, as example.com/en_GB/careers, got %q", board)
	}
	return nil
}

// avatureList reads the search's pages until one is short or brings no new job.
func (r *Reader) avatureList(ctx context.Context, board string, country Country) ([]Posting, bool, error) {
	host, portal, _ := strings.Cut(board, "/")
	postings, seen := []Posting{}, map[string]bool{}
	for offset := 0; offset < maxListJobs; offset += avaturePage {
		if offset > 0 {
			if err := r.nextPage(ctx); err != nil {
				return nil, false, err
			}
		}
		target := &url.URL{Scheme: "https", Host: host, Path: "/" + portal + "/SearchJobs/", RawQuery: url.Values{
			"search": {country.Name}, "jobRecordsPerPage": {strconv.Itoa(avaturePage)}, "jobOffset": {strconv.Itoa(offset)}}.Encode()}
		body, _, err := r.get(ctx, target, "text/html", r.opts.MaxBytes)
		if err != nil {
			return nil, false, err
		}
		jobs, err := avatureJobs(body, target)
		if err != nil {
			return nil, false, err
		}
		fresh := 0
		for _, job := range jobs {
			if !seen[job.ID] {
				seen[job.ID] = true
				postings = append(postings, job)
				fresh++
			}
		}
		if len(jobs) < avaturePage || fresh == 0 {
			return postings, true, nil
		}
	}
	return postings, false, nil
}

// avatureJobs reads a search page's results: an article.article--result with its title linked to the job's page and
// its country in span.job-info-icon_world.
func avatureJobs(body []byte, base *url.URL) ([]Posting, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, fail(NoJobData, err)
	}
	postings := []Posting{}
	walk(doc, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "article" || !hasClass(n, "article--result") {
			return true
		}
		var link, title, country string
		walk(n, func(c *html.Node) bool {
			switch {
			case c.Type != html.ElementNode:
			case c.Data == "a" && link == "" && strings.Contains(attr(c, "href"), "/JobDetail/") && c.Parent != nil && c.Parent.Data == "h3":
				link, title = attr(c, "href"), strings.Join(strings.Fields(nodeText(c)), " ")
			case c.Data == "span" && hasClass(c, "job-info-icon_world"):
				country = strings.TrimSpace(nodeText(c))
			}
			return true
		})
		target, err := base.Parse(link)
		if err != nil || link == "" || title == "" {
			return false
		}
		postings = append(postings, Posting{ID: path.Base(target.Path), URL: target.String(), Places: []string{country},
			Page: Page{Title: title, Country: country}, describe: avatureDetail(target)})
		return false
	})
	return postings, nil
}

// avatureDetail reads a job's page: its ad, its cities and its posting date.
func avatureDetail(target *url.URL) func(ctx context.Context, r *Reader) (*Page, []string, *time.Time, error) {
	return func(ctx context.Context, r *Reader) (*Page, []string, *time.Time, error) {
		body, final, err := r.get(ctx, target, "text/html", r.opts.MaxBytes)
		if err != nil {
			return nil, nil, nil, err
		}
		page, err := readPage(body, final)
		if err != nil {
			return nil, nil, nil, err
		}
		cities := []string{}
		for _, city := range strings.Split(avatureField(body, "City"), ",") {
			if city = strings.TrimSpace(city); city != "" {
				cities = append(cities, city)
			}
		}
		if len(cities) > 0 {
			page.City = cities[0]
		}
		return page, cities, page.posted, nil
	}
}

// avatureField is the value of a field of a job's page: a div.article__content__view__field whose label is name.
func avatureField(body []byte, name string) string {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return ""
	}
	value := ""
	walk(doc, func(n *html.Node) bool {
		if value != "" || n.Type != html.ElementNode || !hasClass(n, "article__content__view__field") {
			return value == ""
		}
		label, text := "", ""
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch {
			case c.Type != html.ElementNode:
			case hasClass(c, "article__content__view__field__label"):
				label = strings.TrimSpace(nodeText(c))
			case hasClass(c, "article__content__view__field__value"):
				text = strings.Join(strings.Fields(nodeText(c)), " ")
			}
		}
		if label == name {
			value = text
		}
		return false
	})
	return value
}
