package fetch

import (
	"bytes"
	"context"
	"fmt"
	"jobs/internal/extract"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// Digi (RCS & RDS) lists its jobs on www.digi.ro/cariere through a search: POST /cariere/search-xhr with the form
// fields action=assistanceSupportCareers, company=Digi, a county and an industry, all required. The answer is HTML: an
// accordion of jobs, each a label (div.accordion-item label.accordion-title) that is the title and the cities it hires
// in ("Consultant Servicii Clienti - Bucuresti, Craiova, Iasi, Oradea"), the input before it (id accordion-item-<id>),
// the ad (div.accordion-content) and an apply link (cariere/aplica/<title>-<id>); "Niciun job găsit!" when there is
// none. The ads carry no date. The same job answers in every county it hires in, so jobs are kept by id. Only the
// industries whose jobs can fall in a domain a person can pick are read, one request at a time, paced as the public
// boards are. There is one board, digi.
const (
	digiBoard    = "digi"
	digiHost     = "www.digi.ro"
	digiEmployer = "Digi"
)

// digiCounties are the counties as the search form names them.
var digiCounties = []string{"Alba", "Arad", "Arges", "Bacau", "Bihor", "Bistrita-Nasaud", "Botosani", "Braila", "Brasov", "Bucuresti",
	"Buzau", "Calarasi", "Caras-Severin", "Cluj", "Constanta", "Covasna", "Dambovita", "Dolj", "Galati", "Giurgiu", "Gorj", "Harghita",
	"Hunedoara", "Ialomita", "Iasi", "Ilfov", "Maramures", "Mehedinti", "Mures", "Neamt", "Olt", "Prahova", "Salaj", "Satu-Mare",
	"Sibiu", "Suceava", "Teleorman", "Timis", "Tulcea", "Valcea", "Vaslui", "Vrancea"}

// digiIndustries are the form's industries whose jobs can be IT, finance or HR: support functions, IT and engineering
// (networks). Sales, media, logistics, customer service and field work are left out.
var digiIndustries = []string{"IT", "Functiuni suport - Financiar, Marketing", "Functiuni suport - HR, Juridic", "Tehnic - inginerie"}

func digiCheck(board string) error {
	if board != digiBoard {
		return fmt.Errorf("the digi board is %q, got %q", digiBoard, board)
	}
	return nil
}

func (r *Reader) digiList(ctx context.Context, _ string, _ Country) ([]Posting, bool, error) {
	target := &url.URL{Scheme: "https", Host: digiHost, Path: "/cariere/search-xhr"}
	postings, at := []Posting{}, map[string]int{}
	for _, industry := range digiIndustries {
		for _, county := range digiCounties {
			form := url.Values{"action": {"assistanceSupportCareers"}, "company": {digiEmployer}, "county": {county}, "industry": {industry}}
			body, _, err := r.guarded(ctx, &r.digi, r.opts.PosturiPause, request{method: http.MethodPost, target: target,
				body: []byte(form.Encode()), kind: "application/x-www-form-urlencoded", limit: r.opts.MaxBytes, media: []string{"text/html"}})
			if err != nil {
				return nil, false, err
			}
			found, err := digiJobs(body)
			if err != nil {
				return nil, false, err
			}
			for _, posting := range found {
				if index, ok := at[posting.ID]; ok {
					postings[index].Places = appendNew(postings[index].Places, county)
					continue
				}
				posting.Places = appendNew(posting.Places, county)
				at[posting.ID] = len(postings)
				postings = append(postings, posting)
			}
		}
	}
	return postings, true, nil
}

func appendNew(places []string, place string) []string {
	for _, have := range places {
		if strings.EqualFold(have, place) {
			return places
		}
	}
	return append(places, place)
}

// digiJobs reads one search answer; an answer with neither jobs nor "Niciun job" is an error page.
func digiJobs(body []byte) ([]Posting, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, fail(NoJobData, err)
	}
	postings := []Posting{}
	walk(doc, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "div" || !hasClass(n, "accordion-item") {
			return true
		}
		var id, name string
		var ad *html.Node
		walk(n, func(c *html.Node) bool {
			switch {
			case c.Type != html.ElementNode:
			case c.Data == "input" && id == "":
				id = strings.TrimPrefix(attr(c, "id"), "accordion-item-")
			case c.Data == "label" && hasClass(c, "accordion-title"):
				name = strings.Join(strings.Fields(nodeText(c)), " ")
			case c.Data == "div" && hasClass(c, "accordion-content"):
				ad = c
			}
			return true
		})
		if id == "" || name == "" || ad == nil {
			return false
		}
		title, cities := digiTitle(name)
		link := &url.URL{Scheme: "https", Host: digiHost, Path: "/cariere/aplica/" + name + "-" + id}
		city := ""
		if len(cities) > 0 {
			city = cities[0]
		}
		postings = append(postings, Posting{ID: id, URL: link.String(), Places: cities, InCountry: true,
			Page: Page{Title: title, Company: digiEmployer, City: city, Location: strings.Join(cities, ", "), Country: "Romania",
				Text: strings.Join(lines(ad, true), "\n"), ReadFrom: "ats_api"}})
		return false
	})
	if len(postings) == 0 && !bytes.Contains(body, []byte("Niciun job")) {
		return nil, fail(NoJobData, fmt.Errorf("digi: an answer with no jobs and no empty-search message"))
	}
	return postings, nil
}

// digiTitle splits off the cities a title ends on, when what follows its last " - " reads as places.
func digiTitle(name string) (string, []string) {
	cut := strings.LastIndex(name, " - ")
	if cut < 0 {
		return name, nil
	}
	cities := []string{}
	for _, part := range strings.Split(name[cut+len(" - "):], ",") {
		if part = strings.TrimSpace(part); part != "" {
			cities = append(cities, part)
		}
	}
	if len(cities) == 0 {
		return name, nil
	}
	if place, _ := extract.Place(cities[0]); place == "" {
		return name, nil
	}
	return strings.TrimSpace(name[:cut]), cities
}
