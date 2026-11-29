package fetch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Mingle (mingle.ro), a Romanian applicant tracking system, serves each company's career page from
// <company>.mingle.ro: /api/boards/careers-page/jobs?company=<company> lists its jobs, 100 a page, each with its ad
// and cities, and the pagination's totalCount and hasNext. A job's page is /ro/apply/<uid>. The board is
// the company's subdomain.
const (
	mingleHost = ".mingle.ro"
	minglePage = 100
)

func mingleBoardOf(host string, _ []string, _ url.Values) (string, bool) {
	company, ok := strings.CutSuffix(host, mingleHost)
	return company, ok && company != "" && !strings.Contains(company, ".")
}

type mingleAnswer struct {
	Data struct {
		Results []struct {
			UID         string        `json:"uid"`
			Title       string        `json:"title"`
			Description string        `json:"description"`
			Locations   []mingleLabel `json:"locations"`
		} `json:"results"`
		Pagination struct {
			TotalCount int  `json:"totalCount"`
			HasNext    bool `json:"hasNext"`
		} `json:"pagination"`
	} `json:"data"`
}

type mingleLabel struct {
	Label string `json:"label"`
}

// mingleList reads every page of the list; complete is false when the jobs read fall short of the total.
func (r *Reader) mingleList(ctx context.Context, company string, _ Country) ([]Posting, bool, error) {
	base := "https://" + url.PathEscape(company) + mingleHost
	postings, ids, total := []Posting{}, map[string]bool{}, 0
	for page := 0; page*minglePage < maxListJobs; page++ {
		if page > 0 {
			if err := r.nextPage(ctx); err != nil {
				return nil, false, err
			}
		}
		body, err := r.json(ctx, http.MethodGet, base+"/api/boards/careers-page/jobs?"+url.Values{"company": {company},
			"page": {strconv.Itoa(page)}, "pageSize": {strconv.Itoa(minglePage)}}.Encode(), nil)
		if err != nil {
			return nil, false, err
		}
		var answer mingleAnswer
		if err := json.Unmarshal(body, &answer); err != nil {
			return nil, false, fail(NoJobData, err)
		}
		total = answer.Data.Pagination.TotalCount
		for _, job := range answer.Data.Results {
			if job.UID == "" || ids[job.UID] {
				continue
			}
			ids[job.UID] = true
			places := []string{}
			for _, location := range job.Locations {
				if place := text(location.Label); place != "" {
					places = append(places, place)
				}
			}
			posting := Posting{ID: job.UID, URL: base + "/ro/apply/" + url.PathEscape(job.UID), Places: places,
				Page: Page{Title: text(job.Title), Text: strings.Join(descriptionLines(job.Description), "\n"), ReadFrom: "ats_api"}}
			if len(places) > 0 {
				posting.Page.City = places[0]
			}
			postings = append(postings, posting)
		}
		if !answer.Data.Pagination.HasNext {
			return postings, len(ids) >= total, nil
		}
	}
	return postings, false, nil
}
