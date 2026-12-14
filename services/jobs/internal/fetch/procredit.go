package fetch

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"path"
	"strings"
	"time"

	"jobs/internal/extract"

	"golang.org/x/net/html"
)

// ProCredit Bank lists its open jobs on www.procreditbank.ro/cariere/pozitii-disponibile/ ("Anunțuri active"), an
// Elementor page: each job a title in an h4 followed by a "Citește anunțul complet" link to /cariere/<slug>. A job's
// page has its title in the h1 and its ad after it, up to the form to apply ("Proces de aplicare online"); the jobs are
// in Romania and name no town. There is one board, procredit.
const (
	procreditBoard = "procredit"
	procreditHost  = "www.procreditbank.ro"
)

func procreditCheck(board string) error {
	if board != procreditBoard {
		return fmt.Errorf("the procredit board is %q, got %q", procreditBoard, board)
	}
	return nil
}

func (r *Reader) procreditList(ctx context.Context, _ string, _ Country) ([]Posting, bool, error) {
	list := &url.URL{Scheme: "https", Host: procreditHost, Path: "/cariere/pozitii-disponibile/"}
	body, _, err := r.get(ctx, list, "text/html", r.opts.MaxBytes)
	if err != nil {
		return nil, false, err
	}
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, false, fail(NoJobData, err)
	}
	postings, seen, title := []Posting{}, map[string]bool{}, ""
	walk(doc, func(n *html.Node) bool {
		switch {
		case n.Type != html.ElementNode:
		case n.Data == "h4":
			title = strings.Join(strings.Fields(nodeText(n)), " ")
			return false
		case n.Data == "a" && strings.Contains(extract.Fold(nodeText(n)), "anuntul complet"):
			target, err := list.Parse(attr(n, "href"))
			if err != nil || target.Host != procreditHost || path.Dir(strings.TrimSuffix(target.Path, "/")) != "/cariere" || title == "" {
				return false
			}
			target.Path = strings.TrimSuffix(target.Path, "/") + "/"
			id := path.Base(target.Path)
			if !seen[id] {
				seen[id] = true
				postings = append(postings, Posting{ID: id, URL: target.String(), InCountry: true,
					Page: Page{Title: title, Country: "Romania"}, describe: procreditAd(target)})
			}
			return false
		}
		return true
	})
	return postings, true, nil
}

// procreditAd reads a job's ad from its page: the lines after its title, up to the form to apply.
func procreditAd(target *url.URL) func(ctx context.Context, r *Reader) (*Page, []string, *time.Time, error) {
	return func(ctx context.Context, r *Reader) (*Page, []string, *time.Time, error) {
		body, _, err := r.get(ctx, target, "text/html", r.opts.MaxBytes)
		if err != nil {
			return nil, nil, nil, err
		}
		doc, err := html.Parse(bytes.NewReader(body))
		if err != nil {
			return nil, nil, nil, fail(NoJobData, err)
		}
		var heading *html.Node
		walk(doc, func(n *html.Node) bool {
			if heading == nil && n.Type == html.ElementNode && n.Data == "h1" {
				heading = n
			}
			return heading == nil
		})
		if heading == nil {
			return nil, nil, nil, fail(NoJobData, errNoAd)
		}
		title := strings.Join(strings.Fields(nodeText(heading)), " ")
		all := lines(doc, true)
		start := -1
		for i, line := range all {
			if start < 0 && line == title {
				start = i + 1
			} else if start >= 0 && strings.HasPrefix(extract.Fold(line), "proces de aplicare") {
				all = all[:i]
				break
			}
		}
		if start < 0 || start >= len(all) {
			return nil, nil, nil, fail(NoJobData, errNoAd)
		}
		return &Page{Text: strings.Join(all[start:], "\n"), ReadFrom: "page_text"}, nil, nil, nil
	}
}
