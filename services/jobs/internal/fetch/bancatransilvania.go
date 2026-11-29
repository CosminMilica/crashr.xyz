package fetch

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Banca Transilvania's careers site (cariere.bancatransilvania.ro) loads its jobs from
// /hrscapi/api/CareersSite/jobOpenings, the call its page makes (not a documented API): every job with its ad and
// cities, and the total in totalItems. A job's page is /joburi-disponibile/<postSlug>; the jobs are in Romania. There
// is one board, banca-transilvania.
const (
	btBoard = "banca-transilvania"
	btHost  = "cariere.bancatransilvania.ro"
	btPage  = 500
)

func btCheck(board string) error {
	if board != btBoard {
		return fmt.Errorf("the banca-transilvania board is %q, got %q", btBoard, board)
	}
	return nil
}

// btList reads the jobs in one page of 500; complete is false when the site has more.
func (r *Reader) btList(ctx context.Context, _ string, _ Country) ([]Posting, bool, error) {
	body, err := r.json(ctx, http.MethodGet, "https://"+btHost+"/hrscapi/api/CareersSite/jobOpenings?"+
		url.Values{"currentPage": {"1"}, "itemsPerPage": {strconv.Itoa(btPage)}}.Encode(), nil)
	if err != nil {
		return nil, false, err
	}
	var answer struct {
		Jobs []struct {
			Slug        string `json:"postSlug"`
			Title       string `json:"title"`
			Description string `json:"description"`
			Locations   []struct {
				Name string `json:"name"`
			} `json:"locations"`
		} `json:"jobOpenings"`
		Total *int `json:"totalItems"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || answer.Total == nil {
		return nil, false, fail(NoJobData, firstError(err, errNoTotal))
	}
	postings := []Posting{}
	for _, job := range answer.Jobs {
		if job.Slug == "" {
			continue
		}
		places := []string{}
		for _, location := range job.Locations {
			if place := text(location.Name); place != "" {
				places = append(places, place)
			}
		}
		postings = append(postings, Posting{ID: job.Slug, URL: "https://" + btHost + "/joburi-disponibile/" + url.PathEscape(job.Slug),
			Places: places, InCountry: true, Page: Page{Title: text(job.Title), Country: "Romania",
				Text: strings.Join(descriptionLines(job.Description), "\n"), ReadFrom: "ats_api"}})
	}
	return postings, len(answer.Jobs) >= *answer.Total, nil
}
