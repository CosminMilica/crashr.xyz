package models

import (
	"time"

	"github.com/google/uuid"
)

// Batch and link states.
const (
	BatchRunning = "running"
	BatchDone    = "done"

	LinkQueued  = "queued"
	LinkReading = "reading"
	LinkAdded   = "added"
	LinkExists  = "exists"
	LinkFailed  = "failed"
)

// BatchRequest is POST /jobs/batch's body.
type BatchRequest struct {
	URLs []string `json:"urls"`
}

// Batch is the job links a person pasted at once, read in the background.
type Batch struct {
	ID         uuid.UUID   `json:"id"`
	Status     string      `json:"status"`
	CreatedAt  time.Time   `json:"created_at"`
	FinishedAt *time.Time  `json:"finished_at"`
	Counts     BatchCounts `json:"counts"`
	Links      []BatchLink `json:"links"`
}

type BatchCounts struct {
	Queued  int `json:"queued"`
	Reading int `json:"reading"`
	Added   int `json:"added"`
	Exists  int `json:"exists"`
	Failed  int `json:"failed"`
}

// BatchLink is one link of a batch: the job it added or found (JobID), or why it failed (Reason).
type BatchLink struct {
	Position int        `json:"position"`
	URL      string     `json:"url"`
	Status   string     `json:"status"`
	Reason   *string    `json:"reason"`
	JobID    *uuid.UUID `json:"job_id"`
}

// Tally sets the counts and the status from the links.
func (b *Batch) Tally() {
	b.Counts = BatchCounts{}
	for _, link := range b.Links {
		switch link.Status {
		case LinkQueued:
			b.Counts.Queued++
		case LinkReading:
			b.Counts.Reading++
		case LinkAdded:
			b.Counts.Added++
		case LinkExists:
			b.Counts.Exists++
		case LinkFailed:
			b.Counts.Failed++
		}
	}
	b.Status = BatchDone
	if b.Counts.Queued+b.Counts.Reading > 0 {
		b.Status = BatchRunning
	}
}
