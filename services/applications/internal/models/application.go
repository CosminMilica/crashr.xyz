// Package models holds the application and skip entities and their payloads.
package models

import (
	"time"

	"github.com/google/uuid"
)

// Application is what a person did with one job. A status timestamp is nil
// when the application never entered that status.
type Application struct {
	JobID          uuid.UUID  `json:"job_id"`
	Status         string     `json:"status"`
	SavedAt        *time.Time `json:"saved_at"`
	CVReadyAt      *time.Time `json:"cv_ready_at"`
	AppliedAt      *time.Time `json:"applied_at"`
	ContactedAt    *time.Time `json:"contacted_at"`
	InterviewAt    *time.Time `json:"interview_at"`
	OfferAt        *time.Time `json:"offer_at"`
	ClosedAt       *time.Time `json:"closed_at"`
	Outcome        *string    `json:"outcome"`
	ContactChannel *string    `json:"contact_channel"`
	ContactNote    *string    `json:"contact_note"`
	Note           *string    `json:"note"`
	RemindOn       *string    `json:"remind_on"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	Score
	Interviews []Interview `json:"interviews"`
	FollowUps  []FollowUp  `json:"follow_ups"`
}

// Score is the match score the person saw when they saved or skipped the job, and the version of the formula that
// gave it; both are nil when the client sent none. Fit is the fit score shown beside it, sent only with both.
type Score struct {
	Score        *int     `json:"score"`
	ScoreVersion *int     `json:"score_version"`
	Fit          *float64 `json:"fit"`
}

type StatusInput struct {
	Status string `json:"status"`
	Score
	Outcome     *string `json:"outcome"`
	Channel     *string `json:"channel"`
	ContactNote *string `json:"contact_note"`
	At          *string `json:"at"`
}

// StatusChange is a validated StatusInput; At is nil for now.
type StatusChange struct {
	Status      string
	Score       Score
	Outcome     *string
	Channel     *string
	ContactNote *string
	At          *time.Time
}

type NoteInput struct {
	Note *string `json:"note"`
}

// Interview is one interview of an application.
type Interview struct {
	ID        uuid.UUID `json:"id"`
	JobID     uuid.UUID `json:"job_id"`
	Round     string    `json:"round"`
	Format    string    `json:"format"`
	StartsAt  time.Time `json:"starts_at"`
	Minutes   int       `json:"minutes"`
	Place     *string   `json:"place"`
	WithWhom  *string   `json:"with_whom"`
	Notes     *string   `json:"notes"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type InterviewInput struct {
	Round    string  `json:"round"`
	Format   string  `json:"format"`
	StartsAt string  `json:"starts_at"`
	Minutes  *int    `json:"minutes"`
	Place    *string `json:"place"`
	WithWhom *string `json:"with_whom"`
	Notes    *string `json:"notes"`
}

// InterviewFields is a validated InterviewInput.
type InterviewFields struct {
	Round    string
	Format   string
	StartsAt time.Time
	Minutes  int
	Place    *string
	WithWhom *string
	Notes    *string
}

// FollowUp is one follow-up the person sent on an application.
type FollowUp struct {
	ID        uuid.UUID `json:"id"`
	JobID     uuid.UUID `json:"job_id"`
	SentAt    time.Time `json:"sent_at"`
	Channel   string    `json:"channel"`
	Note      *string   `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

type FollowUpInput struct {
	Channel string  `json:"channel"`
	SentAt  *string `json:"sent_at"`
	Note    *string `json:"note"`
}

// FollowUpFields is a validated FollowUpInput; SentAt is nil for now.
type FollowUpFields struct {
	Channel string
	SentAt  *time.Time
	Note    *string
}

// RemindInput is a "YYYY-MM-DD" day to follow up on, or null to clear it.
type RemindInput struct {
	RemindOn *string `json:"remind_on"`
}

type ApplicationList struct {
	Items []Application `json:"items"`
}

type SkipList struct {
	JobIDs []uuid.UUID `json:"job_ids"`
}

// FitOverride is a job the person kept anyway although its fit was under their bar, with the fit and the version of
// the formula at that moment.
type FitOverride struct {
	JobID        uuid.UUID `json:"job_id"`
	Fit          float64   `json:"fit"`
	ScoreVersion int       `json:"score_version"`
	KeptAt       time.Time `json:"kept_at"`
}

type FitOverrideInput struct {
	Fit          *float64 `json:"fit"`
	ScoreVersion *int     `json:"score_version"`
}

type FitOverrideList struct {
	Items []FitOverride `json:"items"`
}
