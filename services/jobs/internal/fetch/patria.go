package fetch

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// Patria Bank lists its jobs on www.patriabank.ro/despre-patria/cariere, one HTML page: each job a title linked to
// /despre-patria/cariere/<id>-<slug> and a line with its openings and towns ("5 posturi disponibile în Oradea, Sibiu,
// Deva, pe durată nedeterminată"). A job's page has its ad in section.main-content, before the form to apply; the
// jobs are in Romania. Its server sends a compressed answer with Transfer-Encoding twice, which HTTP clients refuse, so
// its pages are asked for uncompressed. There is one board, patria.
const (
	patriaBoard = "patria"
	patriaHost  = "www.patriabank.ro"
	patriaList  = "/despre-patria/cariere"
)

var patriaTowns = regexp.MustCompile(`(?i)disponibile [îi]n (.+?)(?:, pe durat|$)`)

func patriaCheck(board string) error {
	if board != patriaBoard {
		return fmt.Errorf("the patria board is %q, got %q", patriaBoard, board)
	}
	return nil
}

func (r *Reader) patriaList(ctx context.Context, _ string, _ Country) ([]Posting, bool, error) {
	list := &url.URL{Scheme: "https", Host: patriaHost, Path: patriaList}
	body, err := r.patriaGet(ctx, list)
	if err != nil {
		return nil, false, err
	}
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, false, fail(NoJobData, err)
	}
	postings, seen := []Posting{}, map[string]bool{}
	walk(doc, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "h3" || n.Parent == nil {
			return true
		}
		var link *html.Node
		walk(n, func(c *html.Node) bool {
			if link == nil && c.Type == html.ElementNode && c.Data == "a" {
				link = c
			}
			return link == nil
		})
		if link == nil {
			return false
		}
		target, err := list.Parse(attr(link, "href"))
		if err != nil {
			return false
		}
		title := strings.Join(strings.Fields(nodeText(link)), " ")
		id, _, _ := strings.Cut(path.Base(target.Path), "-")
		if target.Host != patriaHost || path.Dir(target.Path) != patriaList || id == "" || title == "" || seen[id] {
			return false
		}
		seen[id] = true
		places := []string{}
		for c := n.Parent.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && hasClass(c, "line-clamp-2") {
				if match := patriaTowns.FindStringSubmatch(strings.Join(strings.Fields(nodeText(c)), " ")); match != nil {
					for _, town := range strings.Split(match[1], ",") {
						if town = strings.TrimSpace(town); town != "" {
							places = append(places, town)
						}
					}
				}
			}
		}
		postings = append(postings, Posting{ID: id, URL: target.String(), Places: places, InCountry: true,
			Page: Page{Title: title, Country: "Romania"}, describe: patriaAd(target)})
		return false
	})
	return postings, true, nil
}

func (r *Reader) patriaGet(ctx context.Context, target *url.URL) ([]byte, error) {
	body, _, _, err := r.exchange(ctx, request{method: http.MethodGet, target: target, limit: r.opts.MaxBytes, media: []string{"text/html"}, plain: true})
	return body, err
}

// patriaAd reads a job's ad from its page, without the form to apply.
func patriaAd(target *url.URL) func(ctx context.Context, r *Reader) (*Page, []string, *time.Time, error) {
	return func(ctx context.Context, r *Reader) (*Page, []string, *time.Time, error) {
		body, err := r.patriaGet(ctx, target)
		if err != nil {
			return nil, nil, nil, err
		}
		doc, err := html.Parse(bytes.NewReader(body))
		if err != nil {
			return nil, nil, nil, fail(NoJobData, err)
		}
		var ad *html.Node
		walk(doc, func(n *html.Node) bool {
			if ad == nil && n.Type == html.ElementNode && n.Data == "section" && hasClass(n, "main-content") {
				ad = n
			}
			return ad == nil
		})
		if ad == nil {
			return nil, nil, nil, fail(NoJobData, errNoAd)
		}
		var form *html.Node
		walk(ad, func(n *html.Node) bool {
			if form == nil && n.Type == html.ElementNode && attr(n, "id") == "content-form" {
				form = n
			}
			return form == nil
		})
		if form != nil {
			form.Parent.RemoveChild(form)
		}
		return &Page{Text: strings.Join(lines(ad, true), "\n"), ReadFrom: "page_text"}, nil, nil, nil
	}
}
