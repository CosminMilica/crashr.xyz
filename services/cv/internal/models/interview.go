package models

import (
	"time"

	"github.com/google/uuid"
)

// Interview prep states; InterviewNone is a job and language nobody asked one for.
const (
	InterviewNone    = "none"
	InterviewWriting = "writing"
	InterviewReady   = "ready"
	InterviewFailed  = "failed"
)

// Kinds of likely interview questions.
const (
	QuestionRole       = "role"
	QuestionTechnical  = "technical"
	QuestionBehavioral = "behavioral"
	QuestionGap        = "gap"
)

// Rounds of an application's interviews; RoundOther is also every prep written before rounds.
const (
	RoundHR        = "hr"
	RoundTechnical = "technical"
	RoundManager   = "manager"
	RoundFinal     = "final"
	RoundOther     = "other"
)

// Rounds are the rounds a prep is written for.
var Rounds = []string{RoundHR, RoundTechnical, RoundManager, RoundFinal, RoundOther}

// Where a likely question comes from: the ad, or the questions usual for the round.
const (
	FromAd    = "ad"
	FromRound = "round"
)

// How well a story answers a question.
const (
	FitStrong  = "strong"
	FitPartial = "partial"
	FitNone    = "none"
)

// InterviewQuestion is a question the interviewer is likely to ask, why they would ask it, an answer drafted result
// first and the story that answers it: a story of the prep (version 1) or of the person's bank.
type InterviewQuestion struct {
	ID     string   `json:"id"`
	Kind   string   `json:"kind"`
	Source string   `json:"source,omitempty"`
	Text   string   `json:"text"`
	Why    string   `json:"why"`
	Answer []string `json:"answer"`
	Story  *string  `json:"story"`
	Fit    string   `json:"fit"`
	Facts  []string `json:"facts"`
}

// InterviewStory is a STAR story from one role or project. From is the entry as the CV names it, About its profile
// reference ("experience:<id>", "projects:<id>", or "" for the person as a whole).
type InterviewStory struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	From      string   `json:"from"`
	About     string   `json:"about"`
	Situation string   `json:"situation"`
	Task      string   `json:"task"`
	Action    string   `json:"action"`
	Result    string   `json:"result"`
	Facts     []string `json:"facts"`
}

// InterviewMissing is a likely question without a story: what to tell crashr, and the entry it is probably about.
type InterviewMissing struct {
	Question string `json:"question"`
	About    string `json:"about"`
	Hint     string `json:"hint"`
}

// InterviewContent is a prep's text, as written or as the person edited it.
type InterviewContent struct {
	Pitch     []string            `json:"pitch"`
	Questions []InterviewQuestion `json:"questions"`
	Stories   []InterviewStory    `json:"stories"`
	Ask       []string            `json:"ask"`
	Missing   []InterviewMissing  `json:"missing"`
	Sources   map[string]string   `json:"sources"`
}

// InterviewWritten is a prep as kept: its content and what its file is printed with.
type InterviewWritten struct {
	InterviewContent
	Header   CvDocument `json:"header"`
	FileName string     `json:"file_name"`
}

// InterviewPrep is the interview prep for one job, language and round (docs/api/cv.md).
type InterviewPrep struct {
	ID         *uuid.UUID `json:"id"`
	JobID      uuid.UUID  `json:"job_id"`
	Language   string     `json:"language"`
	Round      string     `json:"round"`
	Status     string     `json:"status"`
	Reason     string     `json:"reason"`
	LimitUntil *time.Time `json:"limit_until"`
	Model      string     `json:"model"`
	Refused    int        `json:"refused"`
	InterviewContent
	EditedAt  *time.Time `json:"edited_at"`
	UpdatedAt *time.Time `json:"updated_at"`

	Written *InterviewWritten `json:"-"`
	Edited  *InterviewContent `json:"-"`
	// Rewrite are the bank's stories whose cited facts no longer hold.
	Rewrite []uuid.UUID `json:"-"`
}

// Show fills the content the API returns: the person's edits when there are any, else the text as written.
func (p *InterviewPrep) Show() *InterviewPrep {
	p.InterviewContent = InterviewContent{}
	switch {
	case p.Edited != nil:
		p.InterviewContent = *p.Edited
	case p.Written != nil:
		p.InterviewContent = p.Written.InterviewContent
	}
	p.InterviewContent = p.InterviewContent.NonNil()
	return p
}

// NonNil is the content with empty lists and maps in place of nil ones.
func (c InterviewContent) NonNil() InterviewContent {
	if c.Pitch == nil {
		c.Pitch = []string{}
	}
	if c.Questions == nil {
		c.Questions = []InterviewQuestion{}
	}
	for i := range c.Questions {
		q := &c.Questions[i]
		if q.Facts == nil {
			q.Facts = []string{}
		}
		if q.Answer == nil {
			q.Answer = []string{}
		}
		if q.Story == nil || q.Fit == "" {
			q.Fit = FitNone
		}
	}
	if c.Stories == nil {
		c.Stories = []InterviewStory{}
	}
	for i := range c.Stories {
		if c.Stories[i].Facts == nil {
			c.Stories[i].Facts = []string{}
		}
	}
	if c.Ask == nil {
		c.Ask = []string{}
	}
	if c.Missing == nil {
		c.Missing = []InterviewMissing{}
	}
	if c.Sources == nil {
		c.Sources = map[string]string{}
	}
	return c
}

// InterviewRequest asks for an interview prep in a language, for a round (RoundOther when empty).
type InterviewRequest struct {
	Language string `json:"language"`
	Round    string `json:"round"`
}

// InterviewSource is what a prep is written from: the job, the current profile, the latest ready CV for the job (nil
// without one), the language and round, the person's story bank and the claims they refused.
type InterviewSource struct {
	Job      Job
	Profile  Profile
	CV       *Cv
	Language string
	Round    string
	Bank     []Story
	Refused  []string
}

// InterviewQuestionEdit is the person's wording of a question and its answer.
type InterviewQuestionEdit struct {
	ID     string   `json:"id"`
	Text   string   `json:"text"`
	Why    string   `json:"why"`
	Answer []string `json:"answer"`
}

// InterviewPrepEdit is the person's edit of a ready prep: the questions kept, in their order, the questions to ask and
// the pitch.
type InterviewPrepEdit struct {
	Questions []InterviewQuestionEdit `json:"questions"`
	Ask       []string                `json:"ask"`
	Pitch     []string                `json:"pitch"`
}
