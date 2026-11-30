// Package services runs Claude for the other services and keeps the record of each run.
package services

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"agents/internal/apperrors"
	"agents/internal/claude"
	"agents/internal/data/repositories"
	"agents/internal/identity"
	"agents/internal/models"
)

// Model is what runs a request; *claude.Client is one.
type Model interface {
	Run(ctx context.Context, req claude.Request) (json.RawMessage, error)
	Model() string
	HasToken() bool
}

// RecentRuns is how many runs a list returns.
const RecentRuns = 50

type RunService struct {
	model Model
	runs  repositories.RunRepository
	now   func() time.Time
}

func NewRunService(model Model, runs repositories.RunRepository) *RunService {
	return &RunService{model: model, runs: runs, now: time.Now}
}

// Run asks Claude and records the run for the caller's tenant; it returns the answer and the model that gave it. A run
// that cannot be recorded still returns its answer.
func (s *RunService) Run(ctx context.Context, ident identity.IdentityContext, caller string, in models.RunInput) (json.RawMessage, string, error) {
	if in.Task == "" || in.System == "" || in.Prompt == "" || in.Schema == "" {
		return nil, "", apperrors.NewValidation("task, system, prompt and schema are required")
	}
	model := cmp.Or(in.Model, s.model.Model())
	started := s.now()
	output, err := s.model.Run(ctx, claude.Request{System: in.System, Prompt: in.Prompt, Schema: in.Schema, Model: in.Model, Effort: in.Effort})
	run := models.Run{Caller: caller, Task: in.Task, Model: model, Outcome: Outcome(err), DurationMS: s.now().Sub(started).Milliseconds()}
	if recordErr := s.runs.Record(context.WithoutCancel(ctx), ident, run); recordErr != nil {
		slog.Warn("run not recorded", "caller", caller, "task", in.Task, "error", recordErr)
	}
	return output, model, err
}

// Outcome names how a run ended.
func Outcome(err error) string {
	var limit *claude.LimitError
	switch {
	case err == nil:
		return models.OutcomeOK
	case errors.Is(err, claude.ErrNoToken):
		return models.OutcomeNoToken
	case errors.Is(err, claude.ErrLoginNeeded):
		return models.OutcomeLoginNeeded
	case errors.As(err, &limit):
		return models.OutcomeUsageLimit
	default:
		return models.OutcomeFailed
	}
}

func (s *RunService) Status() models.Status {
	return models.Status{HasToken: s.model.HasToken(), Model: s.model.Model()}
}

// Recent is the tenant's last runs, the newest first.
func (s *RunService) Recent(ctx context.Context, ident identity.IdentityContext) ([]models.Run, error) {
	return s.runs.Recent(ctx, ident, RecentRuns)
}
