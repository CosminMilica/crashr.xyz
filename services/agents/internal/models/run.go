// Package models holds the agents service's request and record types.
package models

import (
	"time"

	"github.com/google/uuid"
)

// Providers that can run a request.
const (
	ProviderClaude = "claude"
	ProviderLocal  = "local"
)

// RunInput is one call a service asks for: what the call is for (Task), the system prompt, the prompt, the JSON schema
// of the answer, and the provider, model and effort when the caller picks them. A call that names no provider runs on
// the task's provider (AGENTS_PROVIDERS), else on Claude. For a local run the model is a gateway alias, and the effort
// is ignored.
type RunInput struct {
	Task     string `json:"task"`
	System   string `json:"system"`
	Prompt   string `json:"prompt"`
	Schema   string `json:"schema"`
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
	Effort   string `json:"effort,omitempty"`
}

// EmbedInput is the texts to turn into vectors.
type EmbedInput struct {
	Input []string `json:"input"`
}

// Outcomes of a run.
const (
	OutcomeOK          = "ok"
	OutcomeNoToken     = "no_token"
	OutcomeLoginNeeded = "login_needed"
	OutcomeUsageLimit  = "usage_limit"
	OutcomeFailed      = "failed"
	// OutcomeLocalUnavailable: the local model did not answer: its gateway is off, unreachable or erroring.
	OutcomeLocalUnavailable = "local_unavailable"
)

// Run is the record of one run, kept per tenant; it holds no prompt and no answer. The fields follow the columns
// Recent selects.
type Run struct {
	ID         uuid.UUID `json:"id"`
	Caller     string    `json:"caller"`
	Task       string    `json:"task"`
	Provider   string    `json:"provider"`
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

// LocalStatus is whether the local model can answer: a gateway is configured and answers now, and the models a run and
// an embedding get when they name none.
type LocalStatus struct {
	Configured bool   `json:"configured"`
	Reachable  bool   `json:"reachable"`
	Model      string `json:"model"`
	EmbedModel string `json:"embed_model"`
}
