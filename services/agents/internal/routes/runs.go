package routes

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"

	platformauth "forge.local/platform-auth-go"

	"agents/internal/apperrors"
	"agents/internal/claude"
	"agents/internal/identity"
	"agents/internal/models"
	"agents/internal/services"
)

// Callers are the gatekeeper service clients that may run Claude or the local model.
var Callers = []string{"svc-cv", "svc-jobs"}

// RunCaller is the client of a request that carries a caller's own service token: a client_credentials token whose
// sub and azp name one of Callers, with no act chain, granted agents:write.
func RunCaller(r *http.Request) (string, bool) {
	verified, ok := platformauth.IdentityFromContext(r.Context())
	if !ok {
		return "", false
	}
	azp, _ := verified.RawClaims["azp"].(string)
	if !slices.Contains(Callers, verified.Subject) || azp != verified.Subject || verified.Actor != "" || !verified.HasScope("agents:write") {
		return "", false
	}
	return verified.Subject, true
}

// RunAnswer is a run's answer: the structured output, the model that gave it and the provider that ran it.
type RunAnswer struct {
	Output   json.RawMessage `json:"output"`
	Model    string          `json:"model"`
	Provider string          `json:"provider"`
}

// EmbedAnswer is the vectors of an embedding request, in the order of its texts, and the model that made them.
type EmbedAnswer struct {
	Vectors [][]float32 `json:"vectors"`
	Model   string      `json:"model"`
}

// RunFailure is why a run gave no answer: an outcome other than ok, and when a usage limit ends.
type RunFailure struct {
	Error string     `json:"error"`
	Until *time.Time `json:"until,omitempty"`
}

func registerRuns(router chi.Router, runs *services.RunService) {
	router.Get("/", handle(func(w http.ResponseWriter, r *http.Request) error {
		recent, err := runs.Recent(r.Context(), requestIdentity(r))
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, map[string]any{"items": recent})
	}))
	router.Get("/claude", handle(func(w http.ResponseWriter, _ *http.Request) error {
		return writeJSON(w, http.StatusOK, runs.Status())
	}))
	router.Get("/local", handle(func(w http.ResponseWriter, r *http.Request) error {
		return writeJSON(w, http.StatusOK, runs.LocalStatus(r.Context()))
	}))
	router.Post("/", handle(func(w http.ResponseWriter, r *http.Request) error {
		caller, ok := RunCaller(r)
		if !ok {
			return apperrors.New(apperrors.PermissionDenied, "only a service named in Callers runs a model")
		}
		var in models.RunInput
		if err := decode(r, &in); err != nil {
			return err
		}
		output, model, provider, err := runs.Run(r.Context(), requestIdentity(r), caller, in)
		var invalid *apperrors.Error
		if errors.As(err, &invalid) {
			return err
		}
		if err != nil {
			return writeFailure(w, err)
		}
		return writeJSON(w, http.StatusOK, RunAnswer{Output: output, Model: model, Provider: provider})
	}))
}

func registerEmbeddings(router chi.Router, runs *services.RunService) {
	router.Post("/", handle(func(w http.ResponseWriter, r *http.Request) error {
		caller, ok := RunCaller(r)
		if !ok {
			return apperrors.New(apperrors.PermissionDenied, "only a service named in Callers runs a model")
		}
		var in models.EmbedInput
		if err := decode(r, &in); err != nil {
			return err
		}
		vectors, model, err := runs.Embed(r.Context(), requestIdentity(r), caller, in)
		var invalid *apperrors.Error
		if errors.As(err, &invalid) {
			return err
		}
		if err != nil {
			return writeFailure(w, err)
		}
		return writeJSON(w, http.StatusOK, EmbedAnswer{Vectors: vectors, Model: model})
	}))
}

func writeFailure(w http.ResponseWriter, err error) error {
	failure, status := RunFailure{Error: services.Outcome(err)}, http.StatusBadGateway
	var limit *claude.LimitError
	switch {
	case errors.As(err, &limit):
		failure.Until, status = &limit.Until, http.StatusTooManyRequests
	case failure.Error == models.OutcomeNoToken || failure.Error == models.OutcomeLoginNeeded || failure.Error == models.OutcomeLocalUnavailable:
		status = http.StatusServiceUnavailable
	}
	return writeJSON(w, status, failure)
}

// requestIdentity returns the identity the auth (or dev) middleware bound.
func requestIdentity(r *http.Request) identity.IdentityContext {
	id, _ := identity.FromContext(r.Context())
	return id
}
