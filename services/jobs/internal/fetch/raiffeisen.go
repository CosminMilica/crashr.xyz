package fetch

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"jobs/internal/extract"
)

// Raiffeisen Bank lists its jobs on cariere.raiffeisen.ro, whose page loads them from /jobs/load?page=<n> (not a
// documented API): 20 jobs a page with the number of pages in data.pagination.last, each with its ad as HTML, its
// cities, its level and work mode in overview, and the time it was posted in board.created_at. A job's page is
// /company/<company>/jobs/<slug>; the jobs are in Romania. The site's robots.txt disallows every path; it is read
// anyway, slowly, as a bank's careers site (docs/job-sources.md). There is one board, raiffeisen.
const (
	raiffeisenBoard = "raiffeisen"
	raiffeisenHost  = "cariere.raiffeisen.ro"
	raiffeisenPage  = 20
)

func raiffeisenCheck(board string) error {
	if board != raiffeisenBoard {
		return fmt.Errorf("the raiffeisen board is %q, got %q", raiffeisenBoard, board)
	}
	return nil
}

type raiffeisenJob struct {
	ID          json.Number `json:"id"`
	Slug        string      `json:"slug"`
	Title       string      `json:"title"`
	URL         string      `json:"url"`
	Description string      `json:"description"`
	Experience  string      `json:"experience_needed"`
	State       string      `json:"mapped_internal_state"`
	Active      bool        `json:"active"`
	Closed      bool        `json:"closed"`
	Visible     bool        `json:"is_visible"`
	Company     struct {
		Slug string `json:"slug"`
	} `json:"company"`
	City []struct {
		Name string `json:"name"`
	} `json:"city"`
	Overview struct {
		Level struct {
			Name string `json:"name"`
		} `json:"Nivel de carieră"`
		Presence []struct {
			Name string `json:"name"`
		} `json:"Prezență"`
	} `json:"overview"`
	Conditions struct {
		DeadlinePassed bool `json:"deadline_passed"`
	} `json:"conditions"`
	Board struct {
		CreatedAt string `json:"created_at"`
	} `json:"board"`
}

// raiffeisenList reads the pages until the last one, or one that brings no new job.
func (r *Reader) raiffeisenList(ctx context.Context, _ string, _ Country) ([]Posting, bool, error) {
	postings, seen := []Posting{}, map[string]bool{}
	for page := 1; page <= maxListJobs/raiffeisenPage; page++ {
		body, err := r.guardedJSON(ctx, &r.raiffeisen, r.opts.PosturiPause, http.MethodGet,
			"https://"+raiffeisenHost+"/jobs/load?"+url.Values{"page": {strconv.Itoa(page)}}.Encode(), nil)
		if err != nil {
			return nil, false, err
		}
		var answer struct {
			Data *struct {
				Jobs       []raiffeisenJob `json:"jobs"`
				Pagination *struct {
					Last int `json:"last"`
				} `json:"pagination"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &answer); err != nil || answer.Data == nil || answer.Data.Pagination == nil {
			return nil, false, fail(NoJobData, fmt.Errorf("raiffeisen: no job list: %v", err))
		}
		fresh := 0
		for _, job := range answer.Data.Jobs {
			if seen[job.ID.String()] {
				continue
			}
			seen[job.ID.String()] = true
			fresh++
			if posting, ok := job.posting(); ok {
				postings = append(postings, posting)
			}
		}
		if page >= answer.Data.Pagination.Last || fresh == 0 {
			return postings, true, nil
		}
	}
	return postings, false, nil
}

// posting reads a job; one that is closed, hidden, past its deadline or open only to the bank's staff is left out.
func (job raiffeisenJob) posting() (Posting, bool) {
	id, title := job.ID.String(), strings.Join(strings.Fields(job.Title), " ")
	if id == "" || title == "" || !job.Active || job.Closed || !job.Visible || job.Conditions.DeadlinePassed ||
		(job.State != "" && !strings.Contains(job.State, "external")) {
		return Posting{}, false
	}
	link, err := url.Parse(job.URL)
	if err != nil || link.Scheme != "https" || link.Host != raiffeisenHost {
		if job.Company.Slug == "" || job.Slug == "" {
			return Posting{}, false
		}
		link = &url.URL{Scheme: "https", Host: raiffeisenHost, Path: "/company/" + job.Company.Slug + "/jobs/" + job.Slug}
	}
	places := []string{}
	for _, city := range job.City {
		if name := strings.TrimSpace(city.Name); name != "" {
			places = append(places, name)
		}
	}
	city := ""
	if len(places) > 0 {
		city = places[0]
	}
	mode := ""
	for _, presence := range job.Overview.Presence {
		if mode = extract.WorkMode(presence.Name); mode != "" {
			break
		}
	}
	var posted *time.Time
	if at, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(job.Board.CreatedAt)); err == nil {
		at = at.UTC()
		posted = &at
	}
	lines := append(descriptionLines(job.Description), descriptionLines(job.Experience)...)
	return Posting{ID: id, URL: link.String(), PostedAt: posted, Places: places, InCountry: true,
		Page: Page{Title: title, City: city, Country: "Romania", WorkMode: mode, Level: raiffeisenLevel(job.Overview.Level.Name),
			Text: strings.Join(lines, "\n"), ReadFrom: "ats_api"}}, true
}

// raiffeisenLevel reads the site's career level: Nivel începător, mediu or superior.
func raiffeisenLevel(name string) string {
	switch extract.Fold(name) {
	case "nivel incepator":
		return "junior"
	case "nivel mediu":
		return "mid"
	case "nivel superior":
		return "senior"
	}
	return ""
}
