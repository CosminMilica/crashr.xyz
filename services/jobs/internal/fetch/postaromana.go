package fetch

import (
	"context"
	"encoding/json"
	"fmt"
	"jobs/internal/extract"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Poșta Română, the national postal company, publishes its vacancies on recrutare.posta-romana.ro, a WordPress site
// with WP Job Manager: /wp-json/wp/v2/job-listings lists every published job, 100 a page, newest first, with the total
// in X-WP-Total. A filled or expired job leaves the list, so the list is complete. A title is the job and its place
// ("ECONOMIST la Departament Economico-Financiar – Contabilitate (P1517617)"), the county is a class of the job
// ("job_listing_region-cluj"), and some ads end on a last day to apply ("nu mai târziu de data de 25.05.2027"). There is
// one board, posta-romana.
const (
	postaBoard    = "posta-romana"
	postaEmployer = "Poșta Română"
	postaPage     = 100
	// maxPostaJobs bounds the list: the site lists about 160.
	maxPostaJobs = 2000
)

func postaCheck(board string) error {
	if board != postaBoard {
		return fmt.Errorf("the posta-romana board is %q, got %q", postaBoard, board)
	}
	return nil
}

var (
	postaCodes    = regexp.MustCompile(`\s*\(\s*P\d+(?:\s*[;,]\s*P\d+)*\s*\)\s*$`)
	postaDeadline = regexp.MustCompile(`nu mai tarziu de(?:\s+data)?(?:\s+de)?\s+`)
)

type postaJob struct {
	ID      int64           `json:"id"`
	DateGMT string          `json:"date_gmt"`
	Link    string          `json:"link"`
	Title   rendered        `json:"title"`
	Content rendered        `json:"content"`
	Classes json.RawMessage `json:"class_list"`
}

type rendered struct {
	Rendered string `json:"rendered"`
}

// postaList reads every page of the list; complete is false when the jobs read fall short of the total, as when a job
// posted between two pages moves the others.
func (r *Reader) postaList(ctx context.Context, _ string, _ Country) ([]Posting, bool, error) {
	postings, ids, total := []Posting{}, map[int64]bool{}, 0
	now := r.opts.Now()
	for page := 1; (page-1)*postaPage < maxPostaJobs; page++ {
		target := &url.URL{Scheme: "https", Host: "recrutare.posta-romana.ro", Path: "/wp-json/wp/v2/job-listings", RawQuery: url.Values{
			"per_page": {strconv.Itoa(postaPage)}, "page": {strconv.Itoa(page)},
			"_fields": {"id,date_gmt,link,title,content,class_list"}}.Encode()}
		body, header, err := r.guarded(ctx, &r.posta, r.opts.PosturiPause,
			request{method: http.MethodGet, target: target, limit: r.opts.MaxAPIBytes, media: []string{"application/json"}})
		if err != nil {
			return nil, false, err
		}
		var jobs []postaJob
		if err := json.Unmarshal(body, &jobs); err != nil {
			return nil, false, fail(NoJobData, err)
		}
		if total, err = strconv.Atoi(header.Get("X-WP-Total")); err != nil {
			return nil, false, fail(NoJobData, errNoTotal)
		}
		for _, job := range jobs {
			if posting, ok := job.posting(now); ok && !ids[job.ID] {
				postings = append(postings, posting)
			}
			ids[job.ID] = true
		}
		if len(jobs) < postaPage || page*postaPage >= total {
			break
		}
	}
	return postings, len(ids) >= total, nil
}

// posting reads a job: its title as the job and its place, its county, its ad and its last day to apply. A job whose
// last day has passed is Closed.
func (job postaJob) posting(now time.Time) (Posting, bool) {
	name := strings.Join(strings.Fields(text(job.Title.Rendered)), " ")
	if job.ID <= 0 || name == "" || job.Link == "" {
		return Posting{}, false
	}
	id := strconv.FormatInt(job.ID, 10)
	title, place := postaTitle(name)
	lines := descriptionLines(job.Content.Rendered)
	closes := postaClosesAt(strings.Join(lines, "\n"))
	if closes != nil && now.After(*closes) {
		return Posting{ID: id, URL: job.Link, Closed: true, InCountry: true, Page: Page{Title: title}}, true
	}
	region := postaRegion(job.classes())
	var posted *time.Time
	if at, err := time.Parse("2006-01-02T15:04:05", job.DateGMT); err == nil {
		posted = &at
	}
	return Posting{ID: id, URL: job.Link, PostedAt: posted, Places: []string{place, region}, InCountry: true, Employer: postaEmployer,
		Page: Page{Title: title, Company: postaEmployer, Location: region, Country: "Romania", Text: strings.Join(lines, "\n"),
			ClosesAt: closes, ReadFrom: "ats_api"}}, true
}

// classes are the job's classes; WordPress writes a list with gaps as an object.
func (job postaJob) classes() []string {
	var list []string
	if json.Unmarshal(job.Classes, &list) == nil {
		return list
	}
	var object map[string]string
	_ = json.Unmarshal(job.Classes, &object)
	for _, class := range object {
		list = append(list, class)
	}
	return list
}

// postaTitle reads a title as the title to show, the job and its place ("Economist · Departament Economico-Financiar –
// Contabilitate"), and the place; the post codes go, and a job in capitals reads as a title.
func postaTitle(name string) (title, place string) {
	name = postaCodes.ReplaceAllString(name, "")
	job, place, found := strings.Cut(name, " la ")
	if head, rest, _ := strings.Cut(job, " ("); head == strings.ToUpper(head) {
		job = strings.TrimSuffix(sentenceCase(head)+" ("+rest, " (")
	}
	if !found {
		return job, ""
	}
	return job + " · " + place, place
}

// postaRegion is a job's county from its region class, "job_listing_region-satu-mare" as "Satu Mare"; the central
// administration (adm-centrala) is in Bucharest.
func postaRegion(classes []string) string {
	for _, class := range classes {
		slug, ok := strings.CutPrefix(class, "job_listing_region-")
		switch {
		case !ok:
		case slug == "adm-centrala":
			return "București"
		default:
			words := strings.Split(slug, "-")
			for i, word := range words {
				words[i] = sentenceCase(word)
			}
			return strings.Join(words, " ")
		}
	}
	return ""
}

// postaClosesAt is the end of the last day to apply an ad names ("nu mai târziu de data de 25.05.2027"), or nil.
func postaClosesAt(ad string) *time.Time {
	folded := extract.Fold(ad)
	for _, phrase := range postaDeadline.FindAllStringIndex(folded, -1) {
		after := folded[phrase[1]:]
		if m := applyDate.FindStringSubmatchIndex(after); m != nil && m[0] == 0 {
			if day := dateOf(after, m); day != nil {
				return day
			}
		}
	}
	return nil
}
