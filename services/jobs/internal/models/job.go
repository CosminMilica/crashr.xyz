// Package models holds the job entities and their request payloads.
package models

import (
	"time"

	"github.com/google/uuid"
)

type Job struct {
	ID               uuid.UUID `json:"id"`
	Title            string    `json:"title"`
	Company          string    `json:"company"`
	City             string    `json:"city"`
	Country          string    `json:"country"`
	WorkMode         string    `json:"work_mode"`
	Level            string    `json:"level"`
	YearsRequired    *int      `json:"years_required"`
	MustHave         []string  `json:"must_have"`
	NiceToHave       []string  `json:"nice_to_have"`
	Responsibilities []string  `json:"responsibilities"`
	// Qualifications and Bonuses are the ad's own lines for what it asks and what is a plus.
	Qualifications []string `json:"qualifications"`
	Bonuses        []string `json:"bonuses"`
	About          string   `json:"about"`
	AboutCompany   string   `json:"about_company"`
	Product        string   `json:"product"`
	Perks          []string `json:"perks"`
	Areas          []string `json:"areas"`
	// Domains are the fields of work the title names (extract.Domains); a person's added job in none is in every one.
	Domains  []string `json:"domains"`
	URL      string   `json:"url"`
	Source   string   `json:"source"`
	ReadFrom string   `json:"read_from"`
	// RequirementsFrom is "rules" or "analysis" (Claude's reading of the ad, written by the cv service).
	RequirementsFrom string    `json:"requirements_from"`
	Sample           bool      `json:"sample"`
	AddedByMe        bool      `json:"added_by_me"`
	CreatedAt        time.Time `json:"created_at"`
	// Origin is the job board platform an imported job was read from; empty for the others.
	Origin   string     `json:"origin"`
	PostedAt *time.Time `json:"posted_at"`
	// ClosedAt is when the job's board stopped listing it; closed jobs leave GET /jobs unless asked by id.
	ClosedAt *time.Time `json:"closed_at"`
	// ClosesAt is the end of the last day to apply, where the board states one.
	ClosesAt *time.Time `json:"closes_at"`
	// RoleSimilarity is how close the ad reads to the roles the request named, 0 to 1; null when none was named or the
	// job has no vector yet.
	RoleSimilarity *float64 `json:"role_similarity"`
}

type JobInput struct {
	Title            string   `json:"title"`
	Company          string   `json:"company"`
	City             string   `json:"city"`
	Country          string   `json:"country"`
	WorkMode         string   `json:"work_mode"`
	Level            string   `json:"level"`
	YearsRequired    *int     `json:"years_required"`
	MustHave         []string `json:"must_have"`
	NiceToHave       []string `json:"nice_to_have"`
	Responsibilities []string `json:"responsibilities"`
	Qualifications   []string `json:"qualifications"`
	Bonuses          []string `json:"bonuses"`
	About            string   `json:"about"`
	AboutCompany     string   `json:"about_company"`
	Perks            []string `json:"perks"`
	URL              string   `json:"url"`
	Source           string   `json:"source"`
	ReadFrom         string   `json:"read_from"`
}

// JobDraft is what POST /jobs/read read, for the person to check and edit.
type JobDraft struct {
	JobInput
	Host string `json:"host"`
}

// SkillsRequest is a person's own texts (their summary, highlights and notes), to find the skills they name.
type SkillsRequest struct {
	Texts []string `json:"texts"`
}

// SkillMention is a skill the texts name, with the sentence that names it.
type SkillMention struct {
	Skill string `json:"skill"`
	Text  string `json:"text"`
}

// SkillMentions are the skills the texts name, in the order they first appear.
type SkillMentions struct {
	Mentions []SkillMention `json:"mentions"`
}

// ReadRequest is a link ({url}) or pasted text ({text, title?, company?, url?}).
type ReadRequest struct {
	URL     string `json:"url"`
	Text    string `json:"text"`
	Title   string `json:"title"`
	Company string `json:"company"`
}

// JobFilter narrows GET /jobs. Q, City, Country and Areas are folded (lower
// case, no diacritics); Cities holds the city's spellings to look for. Domains
// keeps the jobs in any of them, and the caller's added jobs in none.
type JobFilter struct {
	Q             string
	Cities        []string
	Country       string
	IncludeRemote bool
	Areas         []string
	Domains       []string
	Level         string
	// Platforms and Boards, when set, keep the jobs imported from these boards, pair by pair.
	Platforms []string
	Boards    []string
	// IDs asks for these jobs only, closed ones included.
	IDs   []uuid.UUID
	Limit int
	// Offset skips the first jobs of the order, for paging.
	Offset int
}

// JobCard is a job as GET /jobs lists it: what the cards, the match and the filters read. GET /jobs/{id} has the
// whole ad.
type JobCard struct {
	ID            uuid.UUID `json:"id"`
	Title         string    `json:"title"`
	Company       string    `json:"company"`
	City          string    `json:"city"`
	Country       string    `json:"country"`
	WorkMode      string    `json:"work_mode"`
	Level         string    `json:"level"`
	YearsRequired *int      `json:"years_required"`
	MustHave      []string  `json:"must_have"`
	NiceToHave    []string  `json:"nice_to_have"`
	// Responsibilities are the ad's first CardResponsibilities, and About its first CardAbout characters.
	Responsibilities []string   `json:"responsibilities"`
	About            string     `json:"about"`
	Areas            []string   `json:"areas"`
	Domains          []string   `json:"domains"`
	URL              string     `json:"url"`
	Source           string     `json:"source"`
	RequirementsFrom string     `json:"requirements_from"`
	Sample           bool       `json:"sample"`
	AddedByMe        bool       `json:"added_by_me"`
	CreatedAt        time.Time  `json:"created_at"`
	Origin           string     `json:"origin"`
	PostedAt         *time.Time `json:"posted_at"`
	ClosedAt         *time.Time `json:"closed_at"`
	ClosesAt         *time.Time `json:"closes_at"`
	// RoleSimilarity is how close the ad reads to the roles the request named, 0 to 1 (fit.Service); null when none was
	// named or the job has no vector yet.
	RoleSimilarity *float64 `json:"role_similarity"`
}

const (
	CardResponsibilities = 3
	CardAbout            = 300
)

// CardOf is the job's card.
func CardOf(j Job) JobCard {
	about := []rune(j.About)
	return JobCard{ID: j.ID, Title: j.Title, Company: j.Company, City: j.City, Country: j.Country, WorkMode: j.WorkMode,
		Level: j.Level, YearsRequired: j.YearsRequired, MustHave: j.MustHave, NiceToHave: j.NiceToHave,
		Responsibilities: j.Responsibilities[:min(CardResponsibilities, len(j.Responsibilities))],
		About:            string(about[:min(CardAbout, len(about))]), Areas: j.Areas, Domains: j.Domains, URL: j.URL, Source: j.Source,
		RequirementsFrom: j.RequirementsFrom, Sample: j.Sample, AddedByMe: j.AddedByMe, CreatedAt: j.CreatedAt, Origin: j.Origin,
		PostedAt: j.PostedAt, ClosedAt: j.ClosedAt, ClosesAt: j.ClosesAt}
}

type JobList struct {
	Items []JobCard `json:"items"`
	Total int       `json:"total"`
}

// UnreadJobs are catalog jobs whose ad the rules read no requirement from, whole, for the CV service to read.
type UnreadJobs struct {
	Items []Job `json:"items"`
}

// UnreadAd is the shortest ad text (about, responsibilities and qualifications) worth reading for requirements.
const UnreadAd = 300

// RequirementsInput replaces a job's requirements with Claude's reading of its ad.
type RequirementsInput struct {
	MustHave   []string `json:"must_have"`
	NiceToHave []string `json:"nice_to_have"`
}

// ImportedJob is a job read from a company's board, as the importer stores it.
type ImportedJob struct {
	JobInput
	Areas      []string
	Domains    []string
	Origin     string
	ExternalID string
	// FormerID is the id an earlier read kept the job under; the store moves that job to ExternalID.
	FormerID string
	Board    string
	PostedAt *time.Time
	ClosesAt *time.Time
	// AdHash is a digest of the ad's text as read.
	AdHash string
	// Reread is a job whose description was read with an extra request: it is written even when nothing changed, so
	// the store knows when it was read.
	Reread bool
}

// Board is a company's job board the importer reads. FollowedAt is when a
// person followed it; nil for the boards crashr lists itself.
type Board struct {
	Company    string     `json:"company"`
	Platform   string     `json:"platform"`
	Board      string     `json:"board"`
	FollowedAt *time.Time `json:"followed_at"`
}

// BoardOf is the board a job link belongs to, and whether its jobs are
// imported already.
type BoardOf struct {
	Platform string `json:"platform"`
	Board    string `json:"board"`
	Company  string `json:"company"`
	Imported bool   `json:"imported"`
}

// FollowInput follows the board of a job link.
type FollowInput struct {
	URL     string `json:"url"`
	Company string `json:"company"`
}
