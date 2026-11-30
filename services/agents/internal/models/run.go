// Package models holds the agents service's request and record types.
package models

import (
	"time"

	"github.com/google/uuid"
)

// RunInput is one call to Claude a service asks for: what the call is for (Task), the system prompt, the prompt, the
// JSON schema of the answer, and the model and effort when the caller picks them.
type RunInput struct {
	Task   string `json:"task"`
	System string `json:"system"`
	Prompt string `json:"prompt"`
	Schema string `json:"schema"`
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
}

// Outcomes of a run.
const (
	OutcomeOK          = "ok"
	OutcomeNoToken     = "no_token"
	OutcomeLoginNeeded = "login_needed"
	OutcomeUsageLimit  = "usage_limit"
	OutcomeFailed      = "failed"
)

// Run is the record of one run, kept per tenant; it holds no prompt and no answer.
type Run struct {
	ID         uuid.UUID `json:"id"`
	Caller     string    `json:"caller"`
	Task       string    `json:"task"`
	Model      string    `json:"model"`
	Outcome    string    `json:"outcome"`
	DurationMS int64     `json:"duration_ms"`
	CreatedAt  time.Time `json:"created_at"`
}

// Status is whether Claude can answer: a token is installed, and the model a run gets when it names none.
type Status struct {
	HasToken bool   `json:"has_token"`
	Model    string `json:"model"`
}
