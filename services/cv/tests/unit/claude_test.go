package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	platformauth "forge.local/platform-auth-go"

	"cv/internal/claude"
	"cv/internal/identity"
)

type fakeMinter struct {
	tenants []string
	err     error
}

func (m *fakeMinter) Token(_ context.Context, options platformauth.S2SRequestOptions) (string, error) {
	m.tenants = append(m.tenants, options.TenantID)
	return "service-token", m.err
}

// fakeAgents plays the agents service: it answers every run with status and body and keeps what it was sent.
func fakeAgents(t *testing.T, status int, body string) (*httptest.Server, *[]map[string]any, *[]string) {
	t.Helper()
	sent, auth := []map[string]any{}, []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = append(auth, r.Header.Get("Authorization"))
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/runs/claude":
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/runs":
			var payload map[string]any
			_ = json.NewDecoder(r.Body).Decode(&payload)
			sent = append(sent, payload)
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server, &sent, &auth
}

var sampleRequest = claude.Request{Task: "write", System: "You write CVs.", Prompt: `{"facts": []}`, Schema: `{"type":"object"}`}

func TestClaudeAsksTheAgentsServiceForTheTenant(t *testing.T) {
	server, sent, auth := fakeAgents(t, http.StatusOK, `{"output":{"summary":"x"},"model":"claude-sonnet-5-5"}`)
	minter := &fakeMinter{}
	client := claude.New(claude.Config{URL: server.URL, Model: "claude-sonnet-5-5", Effort: "high", Tokens: minter})
	tenant := uuid.New()
	output, err := client.Run(identity.WithContext(context.Background(), identity.New(tenant, "svc-cv")), sampleRequest)
	if err != nil || string(output) != `{"summary":"x"}` {
		t.Fatalf("run: %s %v", output, err)
	}
	equal(t, *sent, []map[string]any{{"task": "write", "system": "You write CVs.", "prompt": `{"facts": []}`, "schema": `{"type":"object"}`,
		"model": "claude-sonnet-5-5", "effort": "high"}})
	equal(t, *auth, []string{"Bearer service-token"})
	equal(t, minter.tenants, []string{tenant.String()})
	equal(t, client.Model(), "claude-sonnet-5-5")

	if _, err := client.Run(context.Background(), sampleRequest); err != nil || minter.tenants[1] != "" {
		t.Fatalf("a run with no identity has no tenant: %v %v", err, minter.tenants)
	}
	minter.err = errors.New("gatekeeper down")
	if _, err := client.Run(context.Background(), sampleRequest); !errors.Is(err, claude.ErrFailed) {
		t.Fatalf("no token to call with: %v", err)
	}
}

func TestClaudeCanNameTheProviderAndTheModelOfARun(t *testing.T) {
	server, sent, _ := fakeAgents(t, http.StatusOK, `{"output":{"a":1},"model":"fast-alt"}`)
	client := claude.New(claude.Config{URL: server.URL, Model: "claude-sonnet-5-5", Effort: "high"})
	local := sampleRequest
	local.Provider, local.Model = "local", "fast-alt"
	if _, err := client.Run(context.Background(), local); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Run(context.Background(), sampleRequest); err != nil {
		t.Fatal(err)
	}
	equal(t, (*sent)[0]["provider"], "local")
	equal(t, (*sent)[0]["model"], "fast-alt")
	if _, named := (*sent)[1]["provider"]; named || (*sent)[1]["model"] != "claude-sonnet-5-5" {
		t.Fatalf("a run that names none keeps the client's model and sends no provider: %v", (*sent)[1])
	}
}

func TestClaudeNamesEachFailureOfTheAgentsService(t *testing.T) {
	until := time.Date(2026, 12, 1, 4, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		status int
		body   string
		check  func(error) bool
	}{
		{http.StatusServiceUnavailable, `{"error":"no_token"}`, func(err error) bool { return errors.Is(err, claude.ErrNoToken) }},
		{http.StatusServiceUnavailable, `{"error":"login_needed"}`, func(err error) bool { return errors.Is(err, claude.ErrLoginNeeded) }},
		{http.StatusTooManyRequests, `{"error":"usage_limit","until":"2026-12-01T04:00:00Z"}`, func(err error) bool {
			var limit *claude.LimitError
			return errors.As(err, &limit) && limit.Until.Equal(until) && limit.Error() == "claude: usage limit until 2026-12-01T04:00:00Z"
		}},
		{http.StatusServiceUnavailable, `{"error":"local_unavailable"}`, func(err error) bool {
			return errors.Is(err, claude.ErrLocalUnavailable) && !errors.Is(err, claude.ErrFailed)
		}},
		{http.StatusBadGateway, `{"error":"failed"}`, func(err error) bool { return errors.Is(err, claude.ErrFailed) }},
		{http.StatusForbidden, `{"code":"PERMISSION_DENIED"}`, func(err error) bool { return errors.Is(err, claude.ErrFailed) }},
		{http.StatusOK, `{"output":[],"model":"m"}`, func(err error) bool { return errors.Is(err, claude.ErrFailed) }},
		{http.StatusOK, `not json`, func(err error) bool { return errors.Is(err, claude.ErrFailed) }},
	} {
		server, _, _ := fakeAgents(t, tc.status, tc.body)
		if _, err := claude.New(claude.Config{URL: server.URL}).Run(context.Background(), sampleRequest); !tc.check(err) {
			t.Errorf("%d %s: %v", tc.status, tc.body, err)
		}
	}
	if _, err := claude.New(claude.Config{URL: "http://127.0.0.1:1"}).Run(context.Background(), sampleRequest); !errors.Is(err, claude.ErrFailed) {
		t.Fatalf("unreachable: %v", err)
	}
	if _, err := claude.New(claude.Config{URL: "http://bad host"}).Run(context.Background(), sampleRequest); !errors.Is(err, claude.ErrFailed) {
		t.Fatalf("bad url: %v", err)
	}
}

func TestClaudeAsksTheAgentsServiceWhetherATokenIsInstalled(t *testing.T) {
	with, _, _ := fakeAgents(t, http.StatusOK, `{"has_token":true,"model":"claude-sonnet-5-5"}`)
	without, _, _ := fakeAgents(t, http.StatusOK, `{"has_token":false,"model":"claude-sonnet-5-5"}`)
	broken, _, _ := fakeAgents(t, http.StatusInternalServerError, `{}`)
	equal(t, claude.New(claude.Config{URL: with.URL}).HasToken(), true)
	equal(t, claude.New(claude.Config{URL: without.URL}).HasToken(), false)
	equal(t, claude.New(claude.Config{URL: broken.URL}).HasToken(), true)
	equal(t, claude.New(claude.Config{URL: "http://127.0.0.1:1"}).HasToken(), true)
}

func TestClaudeConfigFromEnv(t *testing.T) {
	for _, name := range []string{"AGENTS_SERVICE_URL", "CV_MODEL", "CV_EFFORT", "CLAUDE_DEADLINE", "GATEKEEPER_CLIENT_ID", "GATEKEEPER_CLIENT_SECRET",
		"GATEKEEPER_TOKEN_ENDPOINT"} {
		t.Setenv(name, "")
	}
	cfg, err := claude.ConfigFromEnv()
	equal(t, err, nil)
	equal(t, cfg, claude.Config{URL: claude.DefaultURL, Model: claude.DefaultModel, Effort: claude.DefaultEffort, Deadline: claude.DefaultDeadline})
	t.Setenv("AGENTS_SERVICE_URL", "http://agents:5060/")
	t.Setenv("CV_MODEL", "claude-opus-5-5")
	t.Setenv("CV_EFFORT", "medium")
	t.Setenv("CLAUDE_DEADLINE", "90s")
	cfg, _ = claude.ConfigFromEnv()
	equal(t, cfg, claude.Config{URL: "http://agents:5060", Model: "claude-opus-5-5", Effort: "medium", Deadline: 90 * time.Second})
	t.Setenv("CLAUDE_DEADLINE", "soon")
	cfg, _ = claude.ConfigFromEnv()
	equal(t, cfg.Deadline, claude.DefaultDeadline)

	t.Setenv("GATEKEEPER_TOKEN_ENDPOINT", "http://gatekeeper:5000/auth/token")
	if _, err := claude.ConfigFromEnv(); err == nil {
		t.Fatal("a gatekeeper endpoint without a client is refused")
	}
	t.Setenv("GATEKEEPER_CLIENT_ID", "svc-cv")
	t.Setenv("GATEKEEPER_CLIENT_SECRET", "secret")
	if cfg, err := claude.ConfigFromEnv(); err != nil || cfg.Tokens == nil {
		t.Fatalf("service tokens: %+v %v", cfg, err)
	}
	empty := claude.New(claude.Config{})
	equal(t, len(empty.Model()), 0)
}
