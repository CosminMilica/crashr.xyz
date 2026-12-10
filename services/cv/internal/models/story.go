package models

import (
	"time"

	"github.com/google/uuid"
)

// Story states: a story whose cited facts no longer hold is to be written again and is not offered to a prep.
const (
	StoryOK      = "ok"
	StoryRewrite = "rewrite"
)

// Story is a STAR story of the person's bank, from one role or project. From is the entry as the CV names it, About
// its profile reference ("experience:<id>", "projects:<id>"), Owner its fact id when written (E1, P2), and Sources the
// text of each fact it cites.
type Story struct {
	ID         uuid.UUID         `json:"id"`
	Title      string            `json:"title"`
	From       string            `json:"from"`
	About      string            `json:"about"`
	Situation  string            `json:"situation"`
	Task       string            `json:"task"`
	Action     string            `json:"action"`
	Result     string            `json:"result"`
	Reflection string            `json:"reflection"`
	Topics     []string          `json:"topics"`
	Facts      []string          `json:"facts"`
	Sources    map[string]string `json:"sources"`
	Status     string            `json:"status"`
	EditedAt   *time.Time        `json:"edited_at"`
	Owner      string            `json:"-"`
}

// NonNil is the story with empty lists and maps in place of nil ones.
func (s Story) NonNil() Story {
	if s.Topics == nil {
		s.Topics = []string{}
	}
	if s.Facts == nil {
		s.Facts = []string{}
	}
	if s.Sources == nil {
		s.Sources = map[string]string{}
	}
	if s.Status == "" {
		s.Status = StoryOK
	}
	return s
}

// StoryBank is a person's stories in one language and how writing them went (docs/api/cv.md); Status is
// InterviewNone until they ask for one.
type StoryBank struct {
	Language   string     `json:"language"`
	Status     string     `json:"status"`
	Reason     string     `json:"reason"`
	LimitUntil *time.Time `json:"limit_until"`
	Model      string     `json:"-"`
	Refused    int        `json:"-"`
	Stories    []Story    `json:"stories"`
	UpdatedAt  *time.Time `json:"-"`
}

// StoryRequest asks for the story bank in a language.
type StoryRequest struct {
	Language string `json:"language"`
}

// StorySource is what a bank is written from: the current profile, the language, the stories the person edited, which
// are kept, and the claims they refused.
type StorySource struct {
	Profile  Profile
	Language string
	Kept     []Story
	Refused  []string
}

// StoryEdit is the person's wording of a story.
type StoryEdit struct {
	Title      string `json:"title"`
	Situation  string `json:"situation"`
	Task       string `json:"task"`
	Action     string `json:"action"`
	Result     string `json:"result"`
	Reflection string `json:"reflection"`
}

// RefusedClaim is a sentence the person said they cannot defend: never written for them again.
type RefusedClaim struct {
	ID        uuid.UUID `json:"id"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

// RefuseRequest refuses a sentence, and removes it from the prep's pitch and answers when InterviewPrepID is set.
type RefuseRequest struct {
	Text            string     `json:"text"`
	InterviewPrepID *uuid.UUID `json:"interview_prep_id"`
}
