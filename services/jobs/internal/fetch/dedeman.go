package fetch

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Dedeman, the DIY retailer, lists its jobs on recrutare.dedeman.ro, a single-page app whose list comes from one POST
// to /api/sinapsi/jobs ({"request":{"FilterByCity":""}}): every job at once in d.JobAnnounces, each with its id, its
// title (Function), its city and store (WorkingPoint), its ad as HTML (AnnounceText), and its publish date as
// "/Date(<ms>)/". A job's page is /detalii-post?id=<id>. Most jobs are in the stores; the importer keeps those in the
// domains a person can pick. There is one board, dedeman.
const (
	dedemanBoard    = "dedeman"
	dedemanHost     = "recrutare.dedeman.ro"
	dedemanEmployer = "Dedeman"
)

func dedemanCheck(board string) error {
	if board != dedemanBoard {
		return fmt.Errorf("the dedeman board is %q, got %q", dedemanBoard, board)
	}
	return nil
}

type dedemanJob struct {
	ID                string   `json:"Id"`
	Function          string   `json:"Function"`
	City              string   `json:"City"`
	WorkingPoint      string   `json:"WorkingPoint"`
	ContractType      string   `json:"ContractType"`
	FullTime          flexBool `json:"FullTime"`
	AnnounceText      string   `json:"AnnounceText"`
	PublishDate       string   `json:"PublishDate"`
	AcceptsApplicants flexBool `json:"AcceptsApplicants"`
}

// flexBool reads a flag sent as true or as "True"; an absent flag is unset.
type flexBool struct{ set, value bool }

func (f *flexBool) UnmarshalJSON(raw []byte) error {
	text := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	switch strings.ToLower(text) {
	case "true":
		*f = flexBool{set: true, value: true}
	case "false":
		*f = flexBool{set: true}
	}
	return nil
}

var dedemanDate = regexp.MustCompile(`^/Date\((\d+)\)/$`)

func (r *Reader) dedemanList(ctx context.Context, _ string, _ Country) ([]Posting, bool, error) {
	target := &url.URL{Scheme: "https", Host: dedemanHost, Path: "/api/sinapsi/jobs"}
	body, _, err := r.guarded(ctx, &r.dedeman, r.opts.PosturiPause, request{method: http.MethodPost, target: target,
		body: []byte(`{"request":{"FilterByCity":""}}`), kind: "application/json", limit: r.opts.MaxAPIBytes, media: []string{"application/json"}})
	if err != nil {
		return nil, false, err
	}
	var answer struct {
		D *struct {
			JobAnnounces []dedemanJob `json:"JobAnnounces"`
		} `json:"d"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || answer.D == nil {
		return nil, false, fail(NoJobData, fmt.Errorf("dedeman: no job list: %v", err))
	}
	postings, seen := []Posting{}, map[string]bool{}
	for _, job := range answer.D.JobAnnounces {
		if posting, ok := job.posting(); ok && !seen[posting.ID] {
			seen[posting.ID] = true
			postings = append(postings, posting)
		}
	}
	return postings, true, nil
}

// posting reads a job; one that no longer takes applicants is left out, as the site hides it.
func (job dedemanJob) posting() (Posting, bool) {
	title := strings.Join(strings.Fields(job.Function), " ")
	if job.ID == "" || title == "" || (job.AcceptsApplicants.set && !job.AcceptsApplicants.value) {
		return Posting{}, false
	}
	link := (&url.URL{Scheme: "https", Host: dedemanHost, Path: "/detalii-post", RawQuery: url.Values{"id": {job.ID}}.Encode()}).String()
	var posted *time.Time
	if match := dedemanDate.FindStringSubmatch(strings.TrimSpace(job.PublishDate)); match != nil {
		if ms, err := strconv.ParseInt(match[1], 10, 64); err == nil {
			at := time.UnixMilli(ms).UTC()
			posted = &at
		}
	}
	lines := descriptionLines(job.AnnounceText)
	if contract := strings.TrimSpace(job.ContractType); contract != "" {
		lines = append(lines, "Contract: "+contract)
	}
	if job.FullTime.set && !job.FullTime.value {
		lines = append(lines, "Part-time")
	}
	city := strings.TrimSpace(job.City)
	return Posting{ID: job.ID, URL: link, PostedAt: posted, Places: []string{city, job.WorkingPoint}, InCountry: true,
		Page: Page{Title: title, Company: dedemanEmployer, Location: strings.TrimSpace(job.WorkingPoint), City: city, Country: "Romania",
			Text: strings.Join(lines, "\n"), ReadFrom: "ats_api"}}, true
}
