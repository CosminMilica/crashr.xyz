// Package models holds the CV entities, the request and answer payloads of
// docs/api/cv.md, and the views of the profile and the job the service reads.
package models

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Statuses of a CV, in the order a CV goes through them.
const (
	StatusQueued   = "queued"
	StatusWriting  = "writing"
	StatusChecking = "checking"
	StatusReady    = "ready"
	StatusFailed   = "failed"
)

// CvRequest is what the person chose for one CV.
type CvRequest struct {
	JobID     string   `json:"job_id"`
	SkipRoles []string `json:"skip_roles"`
	Focus     []string `json:"focus"`
	Confirmed []int    `json:"confirmed"`
	// Language is the CV's language: "en" (the default) or "ro".
	Language string `json:"language,omitempty"`
}

type RoleSection struct {
	Role    string   `json:"role"`
	Meta    string   `json:"meta"`
	Bullets []string `json:"bullets"`
}

type ProjectSection struct {
	Name    string   `json:"name"`
	Meta    string   `json:"meta"`
	Bullets []string `json:"bullets"`
}

type EducationLine struct {
	Degree string `json:"degree"`
	Meta   string `json:"meta"`
}

// CvDocument is one version of the CV, as printed.
type CvDocument struct {
	Name           string           `json:"name"`
	Headline       string           `json:"headline"`
	Contact        []string         `json:"contact"`
	Links          []string         `json:"links"`
	Summary        string           `json:"summary"`
	Skills         []string         `json:"skills"`
	Experience     []RoleSection    `json:"experience"`
	Projects       []ProjectSection `json:"projects"`
	Education      []EducationLine  `json:"education"`
	Certifications []string         `json:"certifications"`
	Languages      string           `json:"languages"`
	Additional     []string         `json:"additional"`
	// Language is the language the document is written in, "en" or "ro"; its headings follow it.
	Language string `json:"language"`
	// Sections is the order of the sections as the person set it (cvdoc.Sections names them); empty is the usual order.
	Sections []string `json:"sections,omitempty"`
	// Photo is whether the CV shows the person's photo; the image comes from the profile when a file is made, into
	// PhotoData and PhotoType, which are never stored.
	Photo     bool   `json:"photo,omitempty"`
	PhotoData []byte `json:"-"`
	PhotoType string `json:"-"`
}

// AtsCheck is one check a screening system would make. ID names it for the web app, which words it in the person's
// language from ID, N, Of, Title and Items; Label and Hint are the English wording.
type AtsCheck struct {
	ID    string `json:"id"`
	OK    bool   `json:"ok"`
	Label string `json:"label"`
	Hint  string `json:"hint"`
	// N of Of is the count a check reports ("Your requirements in the CV: 7 of 9"); Title is the job's title.
	N     int    `json:"n,omitempty"`
	Of    int    `json:"of,omitempty"`
	Title string `json:"title,omitempty"`
	// Items are the requirements a keywords check names: left out of the CV, out of its top third, or not held.
	Items []string `json:"items,omitempty"`
}

type Ats struct {
	Passed int        `json:"passed"`
	Total  int        `json:"total"`
	Checks []AtsCheck `json:"checks"`
}

type Preview struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Written is what the writer produces for a CV.
type Written struct {
	Highlights []string   `json:"highlights"`
	Profile    CvDocument `json:"profile"`
	Tailored   CvDocument `json:"tailored"`
	Ats        Ats        `json:"ats"`
	Tailoring  *Tailoring `json:"tailoring,omitempty"`
}

// TailoredPriority is a priority of the job and how strongly the CV proves it.
type TailoredPriority struct {
	Theme    string `json:"theme"`
	Strength string `json:"strength"`
}

// Tailoring is how Claude tailored a CV: the angle it took, the job's
// priorities and how strongly the person's facts prove each, and what the review
// changed.
type Tailoring struct {
	Positioning string             `json:"positioning"`
	Priorities  []TailoredPriority `json:"priorities"`
	// Close are the requirements the person knows an equivalent of; the CV shows their category instead.
	Close   []CloseSkill `json:"close"`
	Changes []string     `json:"changes"`
}

// CloseSkill is a requirement the person knows an equivalent of.
type CloseSkill struct {
	Skill    string   `json:"skill"`
	Via      []string `json:"via"`
	Category string   `json:"category"`
}

// Writers of a CV.
const (
	WrittenByClaude = "claude"
	WrittenByRules  = "rules"
)

// Why the rules wrote a CV instead of Claude.
const (
	RulesOff     = "off"           // the service is set to write with the rules
	NoToken      = "no_token"      // no Claude token is installed
	LoginNeeded  = "login_needed"  // the token is expired or revoked
	UsageLimit   = "usage_limit"   // the subscription's usage limit was reached
	ClaudeFailed = "claude_failed" // Claude failed twice or answered something unusable
)

// ErrClaudeUnavailable is a read Claude was not asked for: no token, a dead login or the usage limit.
var ErrClaudeUnavailable = errors.New("claude cannot be asked now")

// WriterStatus is how the service writes CVs now (GET /api/v1/writer).
type WriterStatus struct {
	// Writer is "claude" when the service is set to write with Claude, else "rules".
	Writer string `json:"writer"`
	Model  string `json:"model"`
	// State is "ok", "off", "no_token", "login_needed" or "usage_limit".
	State      string     `json:"state"`
	LimitUntil *time.Time `json:"limit_until"`
}

// Authorship is who wrote a CV and how it went.
type Authorship struct {
	WrittenBy   string     `json:"written_by"`
	Model       string     `json:"model"`
	Refused     int        `json:"refused"`
	RulesReason string     `json:"rules_reason"`
	LimitUntil  *time.Time `json:"limit_until"`
	// Trace is every step of a CV the v2 pipeline wrote (internal/pipeline), kept for debugging; never in the API.
	Trace json.RawMessage `json:"trace,omitempty"`
}

// Cv is a CV as the API returns it. The written parts are nil until the CV is
// ready; Preview is set from the checking step on.
type Cv struct {
	ID         uuid.UUID   `json:"id"`
	JobID      uuid.UUID   `json:"job_id"`
	Status     string      `json:"status"`
	CreatedAt  time.Time   `json:"created_at"`
	UpdatedAt  time.Time   `json:"updated_at"`
	JobTitle   string      `json:"job_title"`
	Company    string      `json:"company"`
	FileName   string      `json:"file_name"`
	Highlights []string    `json:"highlights"`
	Profile    *CvDocument `json:"profile"`
	Tailored   *CvDocument `json:"tailored"`
	Ats        *Ats        `json:"ats"`
	Preview    *Preview    `json:"preview"`
	// Tailoring is set when Claude wrote the CV.
	Tailoring *Tailoring `json:"tailoring"`
	// WrittenBy is "claude" or "rules" once the CV is ready, nil before.
	WrittenBy   *string    `json:"written_by"`
	Model       string     `json:"model"`
	Refused     int        `json:"refused"`
	RulesReason string     `json:"rules_reason"`
	LimitUntil  *time.Time `json:"limit_until"`
	// EditedAt is when the person last edited the tailored CV by hand; nil for a CV as it was written.
	EditedAt *time.Time `json:"edited_at"`
}

// TailoredEdit is the person's own version of a tailored CV's text: the bullets of each role and project in their
// order, the rest as it reads. Names and the titles and dates of each entry stay as written.
type TailoredEdit struct {
	Headline   string     `json:"headline"`
	Summary    string     `json:"summary"`
	Skills     []string   `json:"skills"`
	Experience [][]string `json:"experience"`
	Projects   [][]string `json:"projects"`
	Additional []string   `json:"additional"`
	// Sections is the order of the sections; empty keeps it.
	Sections []string `json:"sections,omitempty"`
	// ExperienceOrder and ProjectsOrder put the roles and projects in a new order, by their index in the CV; empty
	// keeps it. Experience and Projects stay in the CV's order.
	ExperienceOrder []int `json:"experience_order,omitempty"`
	ProjectsOrder   []int `json:"projects_order,omitempty"`
	// Photo turns the person's photo on or off for this CV; nil keeps it.
	Photo *bool `json:"photo,omitempty"`
	// Contact (email, phone, place) and Links (GitHub, LinkedIn and the like) replace the CV's own; nil keeps them.
	Contact []string `json:"contact,omitempty"`
	Links   []string `json:"links,omitempty"`
	// ExperienceEntries, ProjectEntries and EducationEntries are each section's whole list in its final order; nil
	// keeps the section's entries, and Experience and ExperienceOrder (Projects and ProjectsOrder) apply instead.
	ExperienceEntries []EntryEdit `json:"experience_entries,omitempty"`
	ProjectEntries    []EntryEdit `json:"project_entries,omitempty"`
	EducationEntries  []EntryEdit `json:"education_entries,omitempty"`
}

// EntryEdit is one role, project or school of an edited CV: the CV's own by its index, or the profile's by its id.
type EntryEdit struct {
	CV      *int   `json:"cv,omitempty"`
	Profile string `json:"profile,omitempty"`
	// Bullets are a role's or a project's; a school has none.
	Bullets []string `json:"bullets,omitempty"`
}

// ProfileEntries are the roles, projects and schools of the person's current profile, as a CV prints them.
type ProfileEntries struct {
	Experience []ProfileRole      `json:"experience"`
	Projects   []ProfileProject   `json:"projects"`
	Education  []ProfileEducation `json:"education"`
}

type ProfileRole struct {
	ID string `json:"id"`
	RoleSection
}

type ProfileProject struct {
	ID string `json:"id"`
	ProjectSection
}

type ProfileEducation struct {
	ID string `json:"id"`
	EducationLine
}

type CvList struct {
	Items []Cv `json:"items"`
}

// CvSummary is a Cv without what was written, for GET /cvs?view=summary.
type CvSummary struct {
	ID        uuid.UUID `json:"id"`
	JobID     uuid.UUID `json:"job_id"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	JobTitle  string    `json:"job_title"`
	Company   string    `json:"company"`
}

type CvSummaryList struct {
	Items []CvSummary `json:"items"`
}

type Gap struct {
	Skill   string `json:"skill"`
	Ask     string `json:"ask"`
	Example string `json:"example"`
}

// ProbeQuestion is a question Claude asks to make a CV stronger for one job:
// about one of the person's facts, a role or project, or the person.
type ProbeQuestion struct {
	Theme    string `json:"theme"`
	Question string `json:"question"`
	Why      string `json:"why"`
	Example  string `json:"example"`
	// About is the fact or the role the question is about, as the person wrote it; empty for the person as a whole.
	About string `json:"about"`
	// Place is where the answer goes: "experience:<id>", "projects:<id>" or "other" (the person's own notes).
	Place string `json:"place"`
	// Choices are answers the person can pick instead of typing: ranges for a count, a size or a frequency.
	Choices []string `json:"choices"`
}

// Probe states of a job's questions.
const (
	ProbeReady       = "ready"
	ProbePending     = "pending"
	ProbeUnavailable = "unavailable"
	// ProbeIncomplete: the profile is not complete enough to ask Claude anything (cvdoc.ReadyForClaude).
	ProbeIncomplete = "incomplete"
	// ProbeLimited: the person asked for as many analyses as a day allows; Until says when they may ask again.
	ProbeLimited = "limited"
)

// Probe is the questions for one job: ready, still being asked for, or
// unavailable (Claude cannot answer now; Prepare your CV goes on without them).
type Probe struct {
	Status    string          `json:"status"`
	Until     *time.Time      `json:"until,omitempty"`
	Questions []ProbeQuestion `json:"questions"`
}

// Close is a requirement the person has not used but knows a close equivalent of.
type Close struct {
	Skill string   `json:"skill"`
	Via   []string `json:"via"`
	// Category is the kind of tool both are ("cloud infrastructure"), so the web app can word Note in its language.
	Category string `json:"category"`
	Note     string `json:"note"`
}

type Responsibility struct {
	Index    int    `json:"index"`
	Text     string `json:"text"`
	Question string `json:"question"`
	Prefill  string `json:"prefill"`
}

// PrepQuestions is what Prepare your CV asks for one job.
type PrepQuestions struct {
	JobID     uuid.UUID `json:"job_id"`
	BaseScore int       `json:"base_score"`
	// BaseFit is the fit (1.0 to 5.0) Find jobs shows beside BaseScore; nil when the ad gave no requirements.
	BaseFit *float64 `json:"base_fit"`
	// RoleSimilarity is the job's similarity to the person's target roles that BaseScore was made with; null when the
	// jobs service gave none. The web app scores the answers with it, so both scores read the same similarity.
	RoleSimilarity   *float64         `json:"role_similarity"`
	Covered          []string         `json:"covered"`
	Gaps             []Gap            `json:"gaps"`
	Related          []Close          `json:"related"`
	Responsibilities []Responsibility `json:"responsibilities"`
}

// Letter states of a CV's cover letter and messages; LetterNone is a CV nobody asked one for.
const (
	LetterNone    = "none"
	LetterWriting = "writing"
	LetterReady   = "ready"
	LetterFailed  = "failed"
)

// Message is a message to the recruiter: a subject line and its body.
type Message struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// LetterTexts are the texts written for one CV, each ready to send.
type LetterTexts struct {
	CoverLetter    string  `json:"cover_letter"`
	ConnectionNote string  `json:"connection_note"`
	Message        Message `json:"message"`
	FollowUp       Message `json:"follow_up"`
}

// Letter is a CV's cover letter and messages to the recruiter (docs/api/cv.md).
type Letter struct {
	Status    string `json:"status"`
	Recruiter string `json:"recruiter"`
	// Texts are nil until the letter is ready.
	Texts *LetterTexts `json:"texts"`
	Model string       `json:"model"`
	// Refused is how many sentences failed the checks and were left out.
	Refused int `json:"refused"`
	// Reason is why a letter failed: no_token, login_needed, usage_limit or claude_failed.
	Reason     string     `json:"reason"`
	LimitUntil *time.Time `json:"limit_until"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// LetterRequest asks for a CV's cover letter and messages.
type LetterRequest struct {
	// Recruiter is the name to address, optional.
	Recruiter string `json:"recruiter"`
}

// LetterFile is a cover letter, as the person edited it, to export.
type LetterFile struct {
	Text string `json:"text"`
}
