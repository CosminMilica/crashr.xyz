// Package claude asks the agents service to run Claude (docs/api/agents.md) and returns its structured output. The
// service holds the token and the CLI; this client names the model and effort cv wants.
package claude

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	platformauth "forge.local/platform-auth-go"

	"cv/internal/identity"
)

// Defaults of the configuration.
const (
	DefaultURL      = "http://localhost:5060"
	DefaultModel    = "claude-sonnet-5-5"
	DefaultEffort   = "high"
	DefaultDeadline = 180 * time.Second
	statusDeadline  = 5 * time.Second
	maxAnswer       = 4 << 20
)

// Minter mints a service token; *platformauth.S2SClient is one.
type Minter interface {
	Token(ctx context.Context, options platformauth.S2SRequestOptions) (string, error)
}

// Config says where the agents service is and what to ask it for.
type Config struct {
	URL      string
	Model    string
	Effort   string
	Deadline time.Duration
	Tokens   Minter
}

// ConfigFromEnv reads AGENTS_SERVICE_URL, CV_MODEL, CV_EFFORT and CLAUDE_DEADLINE (a Go duration). With
// GATEKEEPER_CLIENT_ID, GATEKEEPER_CLIENT_SECRET and GATEKEEPER_TOKEN_ENDPOINT it calls the service with the
// gatekeeper's service tokens.
func ConfigFromEnv() (Config, error) {
	cfg := Config{
		URL:      strings.TrimRight(envOr("AGENTS_SERVICE_URL", DefaultURL), "/"),
		Model:    envOr("CV_MODEL", DefaultModel),
		Effort:   envOr("CV_EFFORT", DefaultEffort),
		Deadline: DefaultDeadline,
	}
	if raw := strings.TrimSpace(os.Getenv("CLAUDE_DEADLINE")); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			cfg.Deadline = parsed
		}
	}
	id, secret, endpoint := os.Getenv("GATEKEEPER_CLIENT_ID"), os.Getenv("GATEKEEPER_CLIENT_SECRET"), os.Getenv("GATEKEEPER_TOKEN_ENDPOINT")
	if id == "" && secret == "" && endpoint == "" {
		return cfg, nil
	}
	tokens, err := platformauth.NewS2SClient(platformauth.S2SClientConfig{Audience: "svc-agents", TokenEndpoint: endpoint, ClientID: id, ClientSecret: secret})
	if err != nil {
		return Config{}, err
	}
	cfg.Tokens = tokens
	return cfg, nil
}

func envOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

// Failures of a run.
var (
	// ErrNoToken: the agents service has no token installed.
	ErrNoToken = errors.New("claude: no token installed")
	// ErrLoginNeeded: the token is invalid, expired or revoked.
	ErrLoginNeeded = errors.New("claude: login needed")
	// ErrFailed: anything else (the service unreachable, a crash, the deadline, an unusable answer); worth one retry.
	ErrFailed = errors.New("claude: run failed")
	// ErrLocalUnavailable: a run on the local model found no model: no gateway is set, or it is off or out of reach.
	ErrLocalUnavailable = errors.New("claude: local model unavailable")
)

// LimitError is a usage limit of the subscription, until Until.
type LimitError struct {
	Until time.Time
}

func (e *LimitError) Error() string {
	return "claude: usage limit until " + e.Until.UTC().Format(time.RFC3339)
}

// Request is one run: what it is for, the system prompt, the prompt and the JSON schema of the answer.
type Request struct {
	Task   string
	System string
	Prompt string
	Schema string
	// Provider is "claude" or "local" to run on that one; empty runs on the task's provider in the agents service
	// (AGENTS_PROVIDERS), else on Claude. Model, when set, replaces the client's model; for a local run it is a gateway
	// alias.
	Provider string
	Model    string
}

// Client calls the agents service.
type Client struct {
	cfg  Config
	http *http.Client
}

func New(cfg Config) *Client {
	if cfg.Deadline <= 0 {
		cfg.Deadline = DefaultDeadline
	}
	if cfg.URL == "" {
		cfg.URL = DefaultURL
	}
	return &Client{cfg: cfg, http: &http.Client{}}
}

// Model is the model the client asks for.
func (c *Client) Model() string { return c.cfg.Model }

// HasToken reports whether the agents service has a token installed; a service that does not answer is taken to
// have one, so its runs fail and are retried instead of being reported as a missing token.
func (c *Client) HasToken() bool {
	ctx, cancel := context.WithTimeout(context.Background(), statusDeadline)
	defer cancel()
	var status struct {
		HasToken bool `json:"has_token"`
	}
	if code, body, err := c.call(ctx, http.MethodGet, "/api/v1/runs/claude", nil); err != nil || code != http.StatusOK || json.Unmarshal(body, &status) != nil {
		return true
	}
	return status.HasToken
}

// Run sends the request and returns the structured output, an object that matches the schema.
func (c *Client) Run(ctx context.Context, req Request) (json.RawMessage, error) {
	fields := map[string]string{"task": req.Task, "system": req.System, "prompt": req.Prompt, "schema": req.Schema,
		"model": cmp.Or(req.Model, c.cfg.Model), "effort": c.cfg.Effort}
	if req.Provider != "" {
		fields["provider"] = req.Provider
	}
	payload, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	ctx, cancel := context.WithTimeout(ctx, c.cfg.Deadline+10*time.Second)
	defer cancel()
	code, body, err := c.call(ctx, http.MethodPost, "/api/v1/runs", payload)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	if code == http.StatusOK {
		var answer struct {
			Output json.RawMessage `json:"output"`
		}
		_ = json.Unmarshal(body, &answer)
		if output := bytes.TrimSpace(answer.Output); len(output) > 0 && output[0] == '{' {
			return output, nil
		}
		return nil, fmt.Errorf("%w: no structured output", ErrFailed)
	}
	var failure struct {
		Error string     `json:"error"`
		Until *time.Time `json:"until"`
	}
	_ = json.Unmarshal(body, &failure)
	switch {
	case failure.Error == "no_token":
		return nil, ErrNoToken
	case failure.Error == "login_needed":
		return nil, ErrLoginNeeded
	case failure.Error == "usage_limit" && failure.Until != nil:
		return nil, &LimitError{Until: *failure.Until}
	case failure.Error == "local_unavailable":
		return nil, ErrLocalUnavailable
	default:
		return nil, fmt.Errorf("%w: the agents service answered %d %s", ErrFailed, code, strings.TrimSpace(string(body[:min(len(body), 300)])))
	}
}

func (c *Client) call(ctx context.Context, method, path string, payload []byte) (int, []byte, error) {
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.URL+path, body)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.cfg.Tokens != nil {
		options := platformauth.S2SRequestOptions{}
		if ident, ok := identity.FromContext(ctx); ok {
			options.TenantID = ident.TenantID.String()
		}
		token, err := c.cfg.Tokens.Token(ctx, options)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	return resp.StatusCode, raw, err
}
