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

// InterviewQuestion is a question the interviewer is likely to ask, why they would ask it and the story that answers it.
type InterviewQuestion struct {
	ID    string   `json:"id"`
	Kind  string   `json:"kind"`
	Text  string   `json:"text"`
	Why   string   `json:"why"`
	Story *string  `json:"story"`
	Facts []string `json:"facts"`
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

// InterviewPrep is the interview prep for one job and language (docs/api/cv.md).
type InterviewPrep struct {
	ID         *uuid.UUID `json:"id"`
	JobID      uuid.UUID  `json:"job_id"`
	Language   string     `json:"language"`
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
	if c.Questions == nil {
		c.Questions = []InterviewQuestion{}
	}
	for i := range c.Questions {
		if c.Questions[i].Facts == nil {
			c.Questions[i].Facts = []string{}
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

// InterviewRequest asks for an interview prep in a language.
type InterviewRequest struct {
	Language string `json:"language"`
}

// InterviewSource is what a prep is written from: the job, the current profile, the latest ready CV for the job (nil
// without one) and the language.
type InterviewSource struct {
	Job      Job
	Profile  Profile
	CV       *Cv
	Language string
}

// InterviewQuestionEdit is the person's wording of a question.
type InterviewQuestionEdit struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Why  string `json:"why"`
}

// InterviewStoryEdit is the person's wording of a story.
type InterviewStoryEdit struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Situation string `json:"situation"`
	Task      string `json:"task"`
	Action    string `json:"action"`
	Result    string `json:"result"`
}

// InterviewPrepEdit is the person's edit of a ready prep: the questions and stories kept, in their order, and the
// questions to ask.
type InterviewPrepEdit struct {
	Questions []InterviewQuestionEdit `json:"questions"`
	Stories   []InterviewStoryEdit    `json:"stories"`
	Ask       []string                `json:"ask"`
}
