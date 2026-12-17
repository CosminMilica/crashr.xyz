// Package services runs Claude or the local model for the other services and keeps the record of each run.
package services

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"agents/internal/apperrors"
	"agents/internal/claude"
	"agents/internal/data/repositories"
	"agents/internal/identity"
	"agents/internal/local"
	"agents/internal/models"
)

// Model is what runs a request on Claude; *claude.Client is one.
type Model interface {
	Run(ctx context.Context, req claude.Request) (json.RawMessage, error)
	Model() string
	HasToken() bool
}

// Local is what runs a request on the local model; *local.Client is one.
type Local interface {
	Run(ctx context.Context, req local.Request) (json.RawMessage, error)
	Embed(ctx context.Context, texts []string) ([][]float32, string, error)
	Model() string
	EmbedModel() string
	Configured() bool
	Reachable(ctx context.Context) bool
}

// RecentRuns is how many runs a list returns.
const RecentRuns = 50

// Limits of an embedding request: the largest request fits the 1 MB body limit and its vectors the gateway's 4 MB
// answer.
const (
	MaxEmbedTexts = 64
	MaxEmbedText  = 8000
)

type RunService struct {
	model     Model
	local     Local
	providers map[string]string
	runs      repositories.RunRepository
	now       func() time.Time
}

// NewRunService runs every request on Claude; WithLocal adds the local model.
func NewRunService(model Model, runs repositories.RunRepository) *RunService {
	return &RunService{model: model, runs: runs, now: time.Now}
}

// WithLocal lets a request run on the local model, and sets the provider of each task that names none: providers maps
// a task to "claude" or "local".
func (s *RunService) WithLocal(model Local, providers map[string]string) *RunService {
	s.local, s.providers = model, providers
	return s
}

// ParseProviders reads AGENTS_PROVIDERS, "task=provider,task=provider" ("requirements=local,analyze=claude"); an entry
// that is not a task and a known provider is dropped and returned in rejected.
func ParseProviders(raw string) (providers map[string]string, rejected []string) {
	providers = map[string]string{}
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		task, provider, ok := strings.Cut(entry, "=")
		task, provider = strings.TrimSpace(task), strings.TrimSpace(provider)
		if !ok || task == "" || (provider != models.ProviderClaude && provider != models.ProviderLocal) {
			rejected = append(rejected, entry)
			continue
		}
		providers[task] = provider
	}
	return providers, rejected
}

// provider is the one a request runs on: the one it names, else its task's, else Claude.
func (s *RunService) provider(in models.RunInput) (string, error) {
	switch in.Provider {
	case models.ProviderClaude, models.ProviderLocal:
		return in.Provider, nil
	case "":
		return cmp.Or(s.providers[in.Task], models.ProviderClaude), nil
	}
	return "", apperrors.NewValidation("provider must be claude or local")
}

// Run asks the request's provider and records the run for the caller's tenant; it returns the answer, the model that
// gave it and the provider. A run that cannot be recorded still returns its answer.
func (s *RunService) Run(ctx context.Context, ident identity.IdentityContext, caller string, in models.RunInput) (json.RawMessage, string, string, error) {
	if in.Task == "" || in.System == "" || in.Prompt == "" || in.Schema == "" {
		return nil, "", "", apperrors.NewValidation("task, system, prompt and schema are required")
	}
	provider, err := s.provider(in)
	if err != nil {
		return nil, "", "", err
	}
	started := s.now()
	var output json.RawMessage
	var model string
	if provider == models.ProviderLocal {
		if in.Provider == "" {
			// The caller asked for Claude's model; the setting moved its task to the gateway, which knows its own.
			in.Model = ""
		}
		output, model, err = s.runLocal(ctx, in)
	} else {
		model = cmp.Or(in.Model, s.model.Model())
		output, err = s.model.Run(ctx, claude.Request{System: in.System, Prompt: in.Prompt, Schema: in.Schema, Model: in.Model, Effort: in.Effort})
	}
	s.record(ctx, ident, models.Run{Caller: caller, Task: in.Task, Provider: provider, Model: model, Outcome: Outcome(err),
		DurationMS: s.now().Sub(started).Milliseconds()})
	return output, model, provider, err
}

func (s *RunService) runLocal(ctx context.Context, in models.RunInput) (json.RawMessage, string, error) {
	if s.local == nil {
		return nil, in.Model, local.ErrUnavailable
	}
	model := cmp.Or(in.Model, s.local.Model())
	output, err := s.local.Run(ctx, local.Request{System: in.System, Prompt: in.Prompt, Schema: in.Schema, Model: in.Model})
	return output, model, err
}

// Embed turns each text into a vector with the local model and records the run; it returns the vectors and the model.
func (s *RunService) Embed(ctx context.Context, ident identity.IdentityContext, caller string, in models.EmbedInput) ([][]float32, string, error) {
	if len(in.Input) == 0 || len(in.Input) > MaxEmbedTexts {
		return nil, "", apperrors.NewValidation(fmt.Sprintf("input takes between 1 and %d texts", MaxEmbedTexts))
	}
	for _, text := range in.Input {
		if strings.TrimSpace(text) == "" || len(text) > MaxEmbedText {
			return nil, "", apperrors.NewValidation(fmt.Sprintf("each text must be filled and at most %d bytes", MaxEmbedText))
		}
	}
	started := s.now()
	var vectors [][]float32
	var model string
	err := local.ErrUnavailable
	if s.local != nil {
		vectors, model, err = s.local.Embed(ctx, in.Input)
	}
	s.record(ctx, ident, models.Run{Caller: caller, Task: "embed", Provider: models.ProviderLocal, Model: model, Outcome: Outcome(err),
		DurationMS: s.now().Sub(started).Milliseconds()})
	return vectors, model, err
}

func (s *RunService) record(ctx context.Context, ident identity.IdentityContext, run models.Run) {
	if err := s.runs.Record(context.WithoutCancel(ctx), ident, run); err != nil {
		slog.Warn("run not recorded", "caller", run.Caller, "task", run.Task, "error", err)
	}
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
	case errors.Is(err, local.ErrUnavailable):
		return models.OutcomeLocalUnavailable
	default:
		return models.OutcomeFailed
	}
}

func (s *RunService) Status() models.Status {
	return models.Status{HasToken: s.model.HasToken(), Model: s.model.Model()}
}

// LocalStatus is whether the local model is set up and answering now.
func (s *RunService) LocalStatus(ctx context.Context) models.LocalStatus {
	if s.local == nil || !s.local.Configured() {
		return models.LocalStatus{Model: local.DefaultModel, EmbedModel: local.DefaultEmbedModel}
	}
	return models.LocalStatus{Configured: true, Reachable: s.local.Reachable(ctx), Model: s.local.Model(), EmbedModel: s.local.EmbedModel()}
}

// Recent is the tenant's last runs, the newest first.
func (s *RunService) Recent(ctx context.Context, ident identity.IdentityContext) ([]models.Run, error) {
	return s.runs.Recent(ctx, ident, RecentRuns)
}
