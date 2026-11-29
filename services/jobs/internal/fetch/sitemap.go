package fetch

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"jobs/internal/extract"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
)

// A sitemap board is a career site with no job API that lists every job's page in its /sitemap.xml and marks each page
// up as a schema.org JobPosting, in JSON-LD (Société Générale) or microdata (SAP SuccessFactors, as Erste's BCR). The
// board is the site's host and the path its job pages start with: "erstegroup-careers.com/bcr/job/". A sitemap names
// no title or place, so List reads each job's page, once while the sitemap lists it, and keeps the jobs in the country
// or whose page names no place; a page with no JobPosting (BNP Paribas's) is read as its main text, its place a short
// line near its top. Links that differ only in a number (a site's Romanian and English copies of a job) are read once,
// by the lowest link.
const (
	maxSitemaps     = 20
	maxSitemapReads = 1000
	maxTopLines     = 20
	maxPlaceLine    = 40
)

var sitemapNumber = regexp.MustCompile(`^\d+$`)

func sitemapCheck(board string) error {
	host, path, _ := strings.Cut(board, "/")
	if !strings.Contains(host, ".") || path == "" || !strings.HasSuffix(path, "/") || strings.ContainsAny(board, "?#: ") {
		return fmt.Errorf("a sitemap board is a host and the path its job pages start with, as example.com/jobs/, got %q", board)
	}
	return nil
}

// sitemapPages are the pages a sitemap board's last list read, by board then link; nil is a page with no job in the
// country.
type sitemapPages struct {
	mu    sync.Mutex
	pages map[string]map[string]*Posting
}

func (s *sitemapPages) of(board string) map[string]*Posting {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pages[board]
}

func (s *sitemapPages) keep(board string, pages map[string]*Posting) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pages == nil {
		s.pages = map[string]map[string]*Posting{}
	}
	s.pages[board] = pages
}

// sitemapList reads the board's job links from its sitemap and each page not read before; complete is false when a
// page could not be read or the board had more pages than a list reads.
func (r *Reader) sitemapList(ctx context.Context, board string, country Country) ([]Posting, bool, error) {
	host, path, _ := strings.Cut(board, "/")
	links, complete, err := r.sitemapLinks(ctx, host, "/"+path)
	if err != nil {
		return nil, false, err
	}
	known, kept, postings, reads := r.sitemaps.of(board), map[string]*Posting{}, []Posting{}, 0
	for _, link := range links {
		posting, ok := known[link]
		if !ok {
			if reads == maxSitemapReads {
				complete = false
				continue
			}
			if err := r.nextPage(ctx); err != nil {
				return nil, false, err
			}
			reads++
			if posting, err = r.sitemapPage(ctx, link, "/"+path, country); err != nil {
				complete = false
				continue
			}
		}
		kept[link] = posting
		if posting != nil {
			postings = append(postings, *posting)
		}
	}
	r.sitemaps.keep(board, kept)
	return postings, complete, nil
}

type sitemapFile struct {
	URLs     []sitemapLoc `xml:"url"`
	Sitemaps []sitemapLoc `xml:"sitemap"`
}

type sitemapLoc struct {
	Loc string `xml:"loc"`
}

// sitemapLinks reads the job links of a site's sitemap, following a sitemap index to its sitemaps.
func (r *Reader) sitemapLinks(ctx context.Context, host, path string) ([]string, bool, error) {
	byJob, queue, complete := map[string]string{}, []string{"https://" + host + "/sitemap.xml"}, true
	for read := 0; len(queue) > 0; read++ {
		if read == maxSitemaps {
			complete = false
			break
		}
		if read > 0 {
			if err := r.nextPage(ctx); err != nil {
				return nil, false, err
			}
		}
		target, err := url.Parse(queue[0])
		if err != nil || target.Host != host {
			return nil, false, fail(FetchFailed, fmt.Errorf("sitemap %q is not on %s", queue[0], host))
		}
		queue = queue[1:]
		body, _, err := r.send(ctx, http.MethodGet, target, nil, r.opts.MaxAPIBytes, "application/xml", "text/xml")
		if err != nil {
			return nil, false, err
		}
		var file sitemapFile
		if err := xml.Unmarshal(body, &file); err != nil {
			return nil, false, fail(NoJobData, err)
		}
		for _, sitemap := range file.Sitemaps {
			queue = append(queue, strings.TrimSpace(sitemap.Loc))
		}
		for _, entry := range file.URLs {
			link, err := url.Parse(strings.TrimSpace(entry.Loc))
			if err != nil || link.Host != host || !strings.HasPrefix(link.Path, path) || len(link.Path) == len(path) {
				continue
			}
			if job := sitemapJob(link.Path); byJob[job] == "" || link.String() < byJob[job] {
				byJob[job] = link.String()
			}
		}
	}
	links := slices.Sorted(maps.Values(byJob))
	if len(links) > maxListJobs {
		links, complete = links[:maxListJobs], false
	}
	return links, complete, nil
}

// sitemapJob is the path of a job link without its number parts, which tells copies of one job apart.
func sitemapJob(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	return strings.Join(slices.DeleteFunc(parts, sitemapNumber.MatchString), "/")
}

// sitemapPage reads a job's page; a page that is gone, has no job or names a place outside the country is nil.
func (r *Reader) sitemapPage(ctx context.Context, link, path string, country Country) (*Posting, error) {
	target, _ := url.Parse(link)
	body, final, err := r.get(ctx, target, "text/html", r.opts.MaxBytes)
	var status *statusError
	if errors.As(err, &status) && (status.code == http.StatusNotFound || status.code == http.StatusGone) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	page, err := readPage(body, final)
	if err != nil {
		return nil, nil
	}
	places := slices.DeleteFunc([]string{page.Location, page.City, page.Country}, func(place string) bool { return place == "" })
	if len(places) == 0 {
		places = topPlace(page.Text)
	}
	if len(places) > 0 && !country.has(strings.Join(places, ", ")) {
		return nil, nil
	}
	title, place := sitemapTitle(page.Title, places)
	if place != "" {
		page.Title, places = title, append(places, place)
	}
	return &Posting{ID: strings.Trim(strings.TrimPrefix(target.Path, path), "/"), URL: link, PostedAt: page.posted,
		Places: places, Page: *page}, nil
}

// topPlace is the place a page with no JobPosting names in a short line among its first ones ("RO-Bucureşti-Bucharest"
// on BNP Paribas's pages), or nil.
func topPlace(text string) []string {
	lines := strings.Split(text, "\n")
	for _, line := range lines[:min(len(lines), maxTopLines)] {
		line = strings.TrimSpace(strings.TrimPrefix(line, "- "))
		if _, country := extract.Place(line); country != "" && utf8.RuneCountInString(line) <= maxPlaceLine {
			return []string{line}
		}
	}
	return nil
}

// sitemapTitle splits off the place a title ends on ("C++ Technical Leader - IT (Information Technology) - Bucuresti,
// Romania"), when it names one of the job's places.
func sitemapTitle(title string, places []string) (string, string) {
	cut := strings.LastIndex(title, " - ")
	if cut < 0 {
		return title, ""
	}
	tail := extract.Fold(title[cut:])
	for _, place := range places {
		if strings.Contains(tail, extract.Fold(place)) {
			return strings.TrimSpace(title[:cut]), strings.TrimSpace(title[cut+len(" - "):])
		}
	}
	return title, ""
}
