package fetch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"jobs/internal/extract"
	"net/url"
	"path"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// Libra Internet Bank lists its jobs on www.librabank.ro/Cariere, one HTML page of cards: a title that ends on the
// job's city ("App Market Manager - Divizia Marketing - Bucuresti") linked to /Cariere/<title>/<id>, its department
// and its work mode ("Hibrid"). A job's page has its ad in div.jobDescription; the jobs are in Romania. There is one
// board, libra.
const (
	libraBoard = "libra"
	libraHost  = "www.librabank.ro"
)

var errNoAd = errors.New("the page has no job description")

func libraCheck(board string) error {
	if board != libraBoard {
		return fmt.Errorf("the libra board is %q, got %q", libraBoard, board)
	}
	return nil
}

func (r *Reader) libraList(ctx context.Context, _ string, _ Country) ([]Posting, bool, error) {
	list := &url.URL{Scheme: "https", Host: libraHost, Path: "/Cariere"}
	body, _, err := r.get(ctx, list, "text/html", r.opts.MaxBytes)
	if err != nil {
		return nil, false, err
	}
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, false, fail(NoJobData, err)
	}
	postings, seen := []Posting{}, map[string]bool{}
	walk(doc, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "div" || !hasClass(n, "card") {
			return true
		}
		var link, name string
		walk(n, func(c *html.Node) bool {
			if c.Type == html.ElementNode && c.Data == "a" && link == "" && c.Parent != nil && c.Parent.Data == "h3" {
				link, name = attr(c, "href"), strings.Join(strings.Fields(nodeText(c)), " ")
			}
			return link == ""
		})
		target, err := list.Parse(link)
		if err != nil || !strings.HasPrefix(target.Path, "/Cariere/") || name == "" || seen[target.String()] {
			return link == ""
		}
		seen[target.String()] = true
		title, city := libraTitle(name)
		postings = append(postings, Posting{ID: path.Base(target.Path), URL: target.String(), Places: []string{city}, InCountry: true,
			Page: Page{Title: title, City: city, Country: "Romania", WorkMode: extract.WorkMode(nodeText(n))}, describe: libraAd(target)})
		return false
	})
	return postings, true, nil
}

// libraTitle splits off the city a title ends on.
func libraTitle(name string) (title, city string) {
	cut := strings.LastIndex(name, " - ")
	if cut < 0 {
		return name, ""
	}
	if place, _ := extract.Place(name[cut+len(" - "):]); place == "" && extract.CityName(name[cut+len(" - "):]) == "" {
		return name, ""
	}
	return strings.TrimSpace(name[:cut]), strings.TrimSpace(name[cut+len(" - "):])
}

// libraAd reads a job's ad from its page.
func libraAd(target *url.URL) func(ctx context.Context, r *Reader) (*Page, []string, *time.Time, error) {
	return func(ctx context.Context, r *Reader) (*Page, []string, *time.Time, error) {
		body, _, err := r.get(ctx, target, "text/html", r.opts.MaxBytes)
		if err != nil {
			return nil, nil, nil, err
		}
		doc, err := html.Parse(bytes.NewReader(body))
		if err != nil {
			return nil, nil, nil, fail(NoJobData, err)
		}
		var ad *html.Node
		walk(doc, func(n *html.Node) bool {
			if ad == nil && n.Type == html.ElementNode && hasClass(n, "jobDescription") {
				ad = n
			}
			return ad == nil
		})
		if ad == nil {
			return nil, nil, nil, fail(NoJobData, errNoAd)
		}
		return &Page{Text: strings.Join(lines(ad, true), "\n"), ReadFrom: "page_text"}, nil, nil, nil
	}
}
