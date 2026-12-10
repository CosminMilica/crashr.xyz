package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Practice session states; SessionNone is a job, round and language nobody practised yet.
const (
	SessionNone     = "none"
	SessionAsking   = "asking"
	SessionThinking = "thinking"
	SessionFeedback = "feedback"
	SessionFailed   = "failed"
	SessionDone     = "done"
)

// How an answer went; VerdictSkipped is a question the person did not answer.
const (
	VerdictStrong  = "strong"
	VerdictSolid   = "solid"
	VerdictGap     = "gap"
	VerdictSkipped = "skipped"
)

// The actions a practice surface sends.
const (
	ActionSubmitAnswer = "submit_answer"
	ActionSkip         = "skip"
	ActionNext         = "next"
	ActionRetry        = "retry"
	ActionFinish       = "finish"
)

// PracticeQuestion is a question of the prep the session asks.
type PracticeQuestion struct {
	Text   string `json:"text"`
	Why    string `json:"why"`
	Source string `json:"source"`
}

// PracticeFeedback is the checked feedback on one answer.
type PracticeFeedback struct {
	Verdict  string   `json:"verdict"`
	Landed   []string `json:"landed"`
	Sharpen  []string `json:"sharpen"`
	Stronger []string `json:"stronger"`
}

// PracticeTurn is what happened to one question: the person's answer, its verdict (VerdictSkipped included) and the
// feedback on it.
type PracticeTurn struct {
	Answer   string            `json:"answer"`
	Verdict  string            `json:"verdict"`
	Feedback *PracticeFeedback `json:"feedback"`
}

// PracticeSession is a mock interview over one round's prep (docs/api/cv.md). Current is the index of the question
// being asked, Total when done.
type PracticeSession struct {
	ID        *uuid.UUID `json:"id"`
	JobID     uuid.UUID  `json:"job_id"`
	Round     string     `json:"round"`
	Language  string     `json:"language"`
	Status    string     `json:"status"`
	Reason    string     `json:"reason"`
	Current   int        `json:"current"`
	Total     int        `json:"total"`
	LastSeq   int        `json:"last_seq"`
	CreatedAt *time.Time `json:"created_at"`
	UpdatedAt *time.Time `json:"updated_at"`

	Questions []PracticeQuestion `json:"-"`
	Answers   []PracticeTurn     `json:"-"`
}

// PracticeRequest starts a session in a language, for a round (RoundOther when empty).
type PracticeRequest struct {
	Language string `json:"language"`
	Round    string `json:"round"`
}

// PracticeMessage is one A2UI message of a session's surface, with its place in order.
type PracticeMessage struct {
	Seq     int             `json:"seq"`
	Message json.RawMessage `json:"message"`
}

// PracticeMessages are a session's messages after a number, and where the session is.
type PracticeMessages struct {
	Status   string            `json:"status"`
	Reason   string            `json:"reason"`
	LastSeq  int               `json:"last_seq"`
	Messages []PracticeMessage `json:"messages"`
}

// PracticeActed is where a session is after an action.
type PracticeActed struct {
	Status  string `json:"status"`
	LastSeq int    `json:"last_seq"`
}

// PracticeSource is what the feedback on an answer is written from: the job, the current profile, the latest ready CV
// for the job (nil without one), the language and round, the question, the person's answer, their story bank and the
// claims they refused.
type PracticeSource struct {
	Job      Job
	Profile  Profile
	CV       *Cv
	Language string
	Round    string
	Question PracticeQuestion
	Answer   string
	Bank     []Story
	Refused  []string
}

// PracticeOutcome is the checked feedback, or why there is none (a Reason of WriterStatus).
type PracticeOutcome struct {
	Feedback *PracticeFeedback
	Reason   string
	Refused  int
}
