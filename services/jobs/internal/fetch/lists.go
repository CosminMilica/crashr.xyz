package fetch

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"jobs/internal/extract"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// platform is a job board platform List reads: the board a link to it names, how its board names are checked, and
// how a board's list is read.
type platform struct {
	name    string
	boardOf func(host string, parts []string, query url.Values) (board string, ok bool)
	check   func(board string) error
	list    func(r *Reader, ctx context.Context, board string, country Country) ([]Posting, bool, error)
}

// platforms is ordered: a link is the first platform's whose boardOf matches it.
var platforms = []platform{
	{name: "greenhouse", boardOf: greenhouseBoardOf, list: func(r *Reader, ctx context.Context, board string, _ Country) ([]Posting, bool, error) {
		return r.apiList(ctx, "https://boards-api.greenhouse.io/v1/boards/"+url.PathEscape(board)+"/jobs?content=true", greenhouseList)
	}},
	leverPlatform("lever", "jobs.lever.co"),
	leverPlatform("lever-eu", "jobs.eu.lever.co"),
	{name: "ashby", boardOf: onHost("jobs.ashbyhq.com"), list: func(r *Reader, ctx context.Context, board string, _ Country) ([]Posting, bool, error) {
		return r.apiList(ctx, "https://api.ashbyhq.com/posting-api/job-board/"+url.PathEscape(board),
			func(body []byte) ([]Posting, error) { return ashbyList(body, board) })
	}},
	{name: "workday", boardOf: workdayBoardOf, check: func(board string) error { _, _, err := workdaySite(board); return err },
		list: (*Reader).workday},
	{name: "smartrecruiters", boardOf: onHost("jobs.smartrecruiters.com"), list: (*Reader).smartRecruitersList},
	{name: "bamboohr", boardOf: bambooHRBoardOf, list: (*Reader).bambooHRList},
	{name: "recruitee", boardOf: recruiteeBoardOf, list: (*Reader).recruiteeList},
	{name: "workable", boardOf: workableBoardOf, list: (*Reader).workableList},
	{name: "anofm", boardOf: func(string, []string, url.Values) (string, bool) { return "", false }, check: anofmCheck,
		list: (*Reader).anofmList},
	{name: "posturi-gov", boardOf: func(string, []string, url.Values) (string, bool) { return "", false }, check: posturiCheck,
		list: (*Reader).posturiList},
	{name: "posta-romana", boardOf: func(string, []string, url.Values) (string, bool) { return "", false }, check: postaCheck,
		list: (*Reader).postaList},
	{name: "bnr", boardOf: func(string, []string, url.Values) (string, bool) { return "", false }, check: bnrCheck,
		list: (*Reader).bnrList},
	{name: "sitemap", boardOf: func(string, []string, url.Values) (string, bool) { return "", false }, check: sitemapCheck,
		list: (*Reader).sitemapList},
	{name: "avature", boardOf: func(string, []string, url.Values) (string, bool) { return "", false }, check: avatureCheck,
		list: (*Reader).avatureList},
	{name: "mingle", boardOf: mingleBoardOf, list: (*Reader).mingleList},
	{name: "banca-transilvania", boardOf: func(string, []string, url.Values) (string, bool) { return "", false }, check: btCheck,
		list: (*Reader).btList},
	{name: "libra", boardOf: func(string, []string, url.Values) (string, bool) { return "", false }, check: libraCheck,
		list: (*Reader).libraList},
	{name: "raiffeisen", boardOf: func(string, []string, url.Values) (string, bool) { return "", false }, check: raiffeisenCheck,
		list: (*Reader).raiffeisenList},
	{name: "patria", boardOf: func(string, []string, url.Values) (string, bool) { return "", false }, check: patriaCheck,
		list: (*Reader).patriaList},
	{name: "procredit", boardOf: func(string, []string, url.Values) (string, bool) { return "", false }, check: procreditCheck,
		list: (*Reader).procreditList},
	{name: "dedeman", boardOf: func(string, []string, url.Values) (string, bool) { return "", false }, check: dedemanCheck,
		list: (*Reader).dedemanList},
	{name: "digi", boardOf: func(string, []string, url.Values) (string, bool) { return "", false }, check: digiCheck,
		list: (*Reader).digiList},
}

func leverPlatform(name, host string) platform {
	return platform{name: name, boardOf: onHost(host), list: func(r *Reader, ctx context.Context, board string, _ Country) ([]Posting, bool, error) {
		return r.apiList(ctx, leverAPIs[host]+"/v0/postings/"+url.PathEscape(board)+"?mode=json",
			func(body []byte) ([]Posting, error) { return leverList(body, board) })
	}}
}

// onHost reads the board as the first part of the path of a link on host.
func onHost(host string) func(string, []string, url.Values) (string, bool) {
	return func(linkHost string, parts []string, _ url.Values) (string, bool) {
		switch {
		case linkHost != host:
			return "", false
		case len(parts) == 0:
			return "", true
		}
		return parts[0], true
	}
}

func platformNamed(name string) (platform, bool) {
	for _, p := range platforms {
		if p.name == name {
			return p, true
		}
	}
	return platform{}, false
}

// Country is the market a list keeps to on the platforms that filter by
// country (Workday, SmartRecruiters): its ISO code, its English name, and In,
// which tells whether a place such as "Bucharest - Dacia One" is in it.
type Country struct {
	Code string
	Name string
	In   func(place string) bool
}

// has reports whether a place is in the country: by In, else by its name.
func (c Country) has(place string) bool {
	if c.In != nil {
		return c.In(place)
	}
	return strings.Contains(strings.ToLower(place), strings.ToLower(c.Name))
}

// Posting is one job a company's board lists. Places are every location the
// board gives the job. InCountry is set when the platform itself kept the list
// to the country. A posting whose list has no description is read by Describe.
type Posting struct {
	ID        string
	URL       string
	PostedAt  *time.Time
	Places    []string
	InCountry bool
	// Employer is the job's own employer on a board that lists many (ANOFM, posturi.gov.ro), or the institution of a
	// public employer's board (Poșta Română, BNR); "" means the board's company.
	Employer string
	// Closed is a job the list shows as cancelled or suspended: the importer closes it.
	Closed bool
	// FormerID is the id the job was kept under before Describe read its own (posturi.gov.ro's slug).
	FormerID string
	Page     Page
	describe func(ctx context.Context, r *Reader) (*Page, []string, *time.Time, error)
}

// CheckBoard reports whether board is a valid board name on platform.
func CheckBoard(name, board string) error {
	p, ok := platformNamed(name)
	switch {
	case !ok:
		return fmt.Errorf("unknown platform %q", name)
	case p.check != nil:
		return p.check(board)
	case board == "" || strings.ContainsAny(board, "/?# "):
		return fmt.Errorf("a %s board is a name without slashes, got %q", name, board)
	}
	return nil
}

// List reads every job a company's board lists on platform; Workday and
// SmartRecruiters keep to country. complete is false when a board had more jobs
// than a list reads, so the jobs missing from it may still be open.
func (r *Reader) List(ctx context.Context, platform, board string, country Country) (postings []Posting, complete bool, err error) {
	if err := CheckBoard(platform, board); err != nil {
		return nil, false, err
	}
	p, _ := platformNamed(platform)
	return p.list(r, ctx, board, country)
}

// apiList reads a board's whole list from one API call.
func (r *Reader) apiList(ctx context.Context, api string, read func([]byte) ([]Posting, error)) (postings []Posting, complete bool, err error) {
	body, err := r.json(ctx, http.MethodGet, api, nil)
	if err != nil {
		return nil, false, err
	}
	if postings, err = read(body); err != nil {
		return nil, false, fail(NoJobData, err)
	}
	for i := range postings {
		postings[i].Page.ReadFrom = "ats_api"
	}
	return postings, true, nil
}

// NeedsDescribe reports whether the posting's list had no description, so
// Describe reads it with one more request.
func (p *Posting) NeedsDescribe() bool { return p.describe != nil }

// Describe reads a posting's description when its list had none; it does
// nothing for a posting that has it.
func (r *Reader) Describe(ctx context.Context, p *Posting) error {
	if p.describe == nil {
		return nil
	}
	page, places, posted, err := p.describe(ctx, r)
	if err != nil {
		return err
	}
	page.Title, page.Company = extract.FirstOf(page.Title, p.Page.Title), extract.FirstOf(page.Company, p.Page.Company)
	page.City, page.Country, page.WorkMode = extract.FirstOf(page.City, p.Page.City), extract.FirstOf(page.Country, p.Page.Country), extract.FirstOf(page.WorkMode, p.Page.WorkMode)
	page.Level = extract.FirstOf(page.Level, p.Page.Level)
	if page.ID != "" && page.ID != p.ID {
		p.FormerID, p.ID = p.ID, page.ID
	}
	p.Page, p.Places, p.describe = *page, append(p.Places, places...), nil
	if posted != nil {
		p.PostedAt = posted
	}
	return nil
}

// nextPage waits PagePause before a list's next page.
func (r *Reader) nextPage(ctx context.Context) error {
	if r.opts.PagePause <= 0 {
		return nil
	}
	return wait(ctx, r.opts.PagePause)
}

// maxListJobs caps the jobs one board's paged list reads (Workday, SmartRecruiters).
const maxListJobs = 5000

// json calls a board API and returns its JSON answer.
func (r *Reader) json(ctx context.Context, method, api string, body any) ([]byte, error) {
	call, err := r.jsonCall(method, api, body)
	if err != nil {
		return nil, err
	}
	answer, _, _, err := r.exchange(ctx, call)
	return answer, err
}

// guardedJSON is json through a guarded site's pacing and pause.
func (r *Reader) guardedJSON(ctx context.Context, g *guard, pause time.Duration, method, api string, body any) ([]byte, error) {
	call, err := r.jsonCall(method, api, body)
	if err != nil {
		return nil, err
	}
	answer, _, err := r.guarded(ctx, g, pause, call)
	return answer, err
}

func (r *Reader) jsonCall(method, api string, body any) (request, error) {
	target, err := url.Parse(api)
	if err != nil {
		return request{}, fail(FetchFailed, err)
	}
	var payload []byte
	if body != nil {
		if payload, err = json.Marshal(body); err != nil {
			return request{}, fail(FetchFailed, err)
		}
	}
	return request{method: method, target: target, body: payload, kind: "application/json", limit: r.opts.MaxAPIBytes,
		media: []string{"application/json"}}, nil
}

type greenhouseJob struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	CompanyName string `json:"company_name"`
	Location    struct {
		Name string `json:"name"`
	} `json:"location"`
	Offices []struct {
		Location string `json:"location"`
	} `json:"offices"`
	Content        string `json:"content"`
	AbsoluteURL    string `json:"absolute_url"`
	FirstPublished string `json:"first_published"`
	UpdatedAt      string `json:"updated_at"`
}

// page reads the job; Greenhouse escapes the content's HTML once more.
func (j greenhouseJob) page() *Page {
	return &Page{Title: text(j.Title), Company: text(j.CompanyName), Location: text(j.Location.Name),
		Text: strings.Join(descriptionLines(j.Content), "\n")}
}

func greenhouseList(body []byte) ([]Posting, error) {
	var listing struct {
		Jobs []greenhouseJob `json:"jobs"`
	}
	if err := json.Unmarshal(body, &listing); err != nil {
		return nil, err
	}
	postings := []Posting{}
	for _, job := range listing.Jobs {
		places := []string{text(job.Location.Name)}
		for _, office := range job.Offices {
			places = append(places, text(office.Location))
		}
		postings = append(postings, Posting{ID: strconv.FormatInt(job.ID, 10), URL: job.AbsoluteURL,
			PostedAt: timeOf(extract.FirstOf(job.FirstPublished, job.UpdatedAt)), Places: places, Page: *job.page()})
	}
	return postings, nil
}

type leverPosting struct {
	ID         string `json:"id"`
	Text       string `json:"text"`
	HostedURL  string `json:"hostedUrl"`
	CreatedAt  int64  `json:"createdAt"`
	Categories struct {
		Location     string   `json:"location"`
		AllLocations []string `json:"allLocations"`
	} `json:"categories"`
	WorkplaceType string `json:"workplaceType"`
	Country       string `json:"country"`
	Description   string `json:"description"`
	Lists         []struct {
		Text    string `json:"text"`
		Content string `json:"content"`
	} `json:"lists"`
	Additional string `json:"additional"`
}

func (p leverPosting) page(site string) *Page {
	description := p.Description
	for _, list := range p.Lists {
		description += "<h3>" + html.EscapeString(list.Text) + "</h3><ul>" + list.Content + "</ul>"
	}
	description += p.Additional
	return &Page{Title: text(p.Text), Company: slugName(site), Location: text(p.Categories.Location),
		Country: text(p.Country), WorkMode: workplace(p.WorkplaceType),
		Text: strings.Join(descriptionLines(description), "\n")}
}

func leverList(body []byte, site string) ([]Posting, error) {
	var listing []leverPosting
	if err := json.Unmarshal(body, &listing); err != nil {
		return nil, err
	}
	postings := []Posting{}
	for _, posting := range listing {
		var posted *time.Time
		if posting.CreatedAt > 0 {
			at := time.UnixMilli(posting.CreatedAt).UTC()
			posted = &at
		}
		places := append([]string{text(posting.Categories.Location)}, posting.Categories.AllLocations...)
		postings = append(postings, Posting{ID: posting.ID, URL: posting.HostedURL, PostedAt: posted, Places: places, Page: *posting.page(site)})
	}
	return postings, nil
}

type ashbyJob struct {
	ID                 string `json:"id"`
	Title              string `json:"title"`
	JobURL             string `json:"jobUrl"`
	PublishedAt        string `json:"publishedAt"`
	IsListed           *bool  `json:"isListed"`
	Location           string `json:"location"`
	SecondaryLocations []struct {
		Location string `json:"location"`
	} `json:"secondaryLocations"`
	IsRemote      bool   `json:"isRemote"`
	WorkplaceType string `json:"workplaceType"`
	Address       struct {
		PostalAddress struct {
			AddressLocality string `json:"addressLocality"`
			AddressCountry  string `json:"addressCountry"`
		} `json:"postalAddress"`
	} `json:"address"`
	DescriptionHTML string `json:"descriptionHtml"`
}

type ashbyBoard struct {
	Jobs []ashbyJob `json:"jobs"`
}

func (j ashbyJob) page(boardName string) *Page {
	mode := workplace(j.WorkplaceType)
	if mode == "" && j.IsRemote {
		mode = "remote"
	}
	return &Page{Title: text(j.Title), Company: slugName(boardName), Location: text(j.Location),
		City: text(j.Address.PostalAddress.AddressLocality), Country: text(j.Address.PostalAddress.AddressCountry),
		WorkMode: mode, Text: strings.Join(descriptionLines(j.DescriptionHTML), "\n")}
}

func ashbyList(body []byte, boardName string) ([]Posting, error) {
	var listing ashbyBoard
	if err := json.Unmarshal(body, &listing); err != nil {
		return nil, err
	}
	postings := []Posting{}
	for _, job := range listing.Jobs {
		if job.IsListed != nil && !*job.IsListed {
			continue
		}
		places := []string{text(job.Location), text(job.Address.PostalAddress.AddressCountry)}
		for _, other := range job.SecondaryLocations {
			places = append(places, text(other.Location))
		}
		postings = append(postings, Posting{ID: job.ID, URL: job.JobURL, PostedAt: timeOf(job.PublishedAt), Places: places, Page: *job.page(boardName)})
	}
	return postings, nil
}

// timeOf parses an RFC 3339 time, or returns nil.
func timeOf(value string) *time.Time {
	at, err := time.Parse(time.RFC3339, strings.TrimSpace(value))
	if err != nil {
		return nil
	}
	at = at.UTC()
	return &at
}
