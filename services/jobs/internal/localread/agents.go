package localread

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	platformauth "forge.local/platform-auth-go"
)

// Defaults of the agents client.
const (
	DefaultAgentsURL = "http://localhost:5060"
	// DefaultDeadline is how long one run may take; a local model answers a line in seconds.
	DefaultDeadline = 120 * time.Second
	maxAnswer       = 4 << 20
	maxBodyShown    = 300
)

// Minter mints a service token; *platformauth.S2SClient is one.
type Minter interface {
	Token(ctx context.Context, options platformauth.S2SRequestOptions) (string, error)
}

// AgentsConfig says where the agents service is and who calls it. TenantID is the tenant the runs are recorded for.
type AgentsConfig struct {
	URL      string
	TenantID string
	Deadline time.Duration
	Tokens   Minter
}

// AgentsConfigFromEnv reads AGENTS_SERVICE_URL and AGENTS_TENANT_ID. With GATEKEEPER_CLIENT_ID, GATEKEEPER_CLIENT_SECRET
// and GATEKEEPER_TOKEN_ENDPOINT it calls the service with the gatekeeper's service tokens.
func AgentsConfigFromEnv() (AgentsConfig, error) {
	cfg := AgentsConfig{
		URL:      strings.TrimRight(envOr("AGENTS_SERVICE_URL", DefaultAgentsURL), "/"),
		TenantID: strings.TrimSpace(os.Getenv("AGENTS_TENANT_ID")),
		Deadline: DefaultDeadline,
	}
	id, secret, endpoint := os.Getenv("GATEKEEPER_CLIENT_ID"), os.Getenv("GATEKEEPER_CLIENT_SECRET"), os.Getenv("GATEKEEPER_TOKEN_ENDPOINT")
	if id == "" && secret == "" && endpoint == "" {
		return cfg, nil
	}
	tokens, err := platformauth.NewS2SClient(platformauth.S2SClientConfig{Audience: "svc-agents", TokenEndpoint: endpoint, ClientID: id, ClientSecret: secret})
	if err != nil {
		return AgentsConfig{}, err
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

// Agents runs requests through the agents service (docs/api/agents.md).
type Agents struct {
	cfg  AgentsConfig
	http *http.Client
}

func NewAgents(cfg AgentsConfig) *Agents {
	if cfg.Deadline <= 0 {
		cfg.Deadline = DefaultDeadline
	}
	if cfg.URL == "" {
		cfg.URL = DefaultAgentsURL
	}
	return &Agents{cfg: cfg, http: &http.Client{}}
}

// Run sends the request and returns the structured output. A run that found no model, or that Claude could not take
// now, is ErrUnavailable; anything else that gives no answer is ErrFailed.
func (a *Agents) Run(ctx context.Context, req Request) (json.RawMessage, error) {
	payload, err := json.Marshal(map[string]string{"task": req.Task, "system": req.System, "prompt": req.Prompt, "schema": req.Schema,
		"provider": req.Provider, "model": req.Model})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	ctx, cancel := context.WithTimeout(ctx, a.cfg.Deadline)
	defer cancel()
	code, body, err := a.post(ctx, "/api/v1/runs", a.cfg.TenantID, payload)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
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
		Error string `json:"error"`
	}
	_ = json.Unmarshal(body, &failure)
	switch failure.Error {
	case "local_unavailable", "no_token", "login_needed", "usage_limit":
		return nil, fmt.Errorf("%w: %s", ErrUnavailable, failure.Error)
	}
	return nil, fmt.Errorf("%w: the agents service answered %d %s", ErrFailed, code, strings.TrimSpace(string(body[:min(len(body), maxBodyShown)])))
}

// EmbedFor turns each text into a vector with the local model through the agents service, for the tenant: the vectors in
// the order of the texts. A model that is off is ErrUnavailable.
func (a *Agents) EmbedFor(ctx context.Context, tenantID string, texts []string) ([][]float32, error) {
	payload, err := json.Marshal(map[string]any{"input": texts})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	ctx, cancel := context.WithTimeout(ctx, a.cfg.Deadline)
	defer cancel()
	code, body, err := a.post(ctx, "/api/v1/embeddings", tenantID, payload)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if code != http.StatusOK {
		var failure struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(body, &failure)
		if failure.Error == "local_unavailable" {
			return nil, fmt.Errorf("%w: %s", ErrUnavailable, failure.Error)
		}
		return nil, fmt.Errorf("%w: the agents service answered %d %s", ErrFailed, code, strings.TrimSpace(string(body[:min(len(body), maxBodyShown)])))
	}
	var answer struct {
		Vectors [][]float32 `json:"vectors"`
	}
	if json.Unmarshal(body, &answer) != nil || len(answer.Vectors) != len(texts) {
		return nil, fmt.Errorf("%w: expected %d vectors", ErrFailed, len(texts))
	}
	return answer.Vectors, nil
}

func (a *Agents) post(ctx context.Context, path, tenantID string, payload []byte) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.URL+path, bytes.NewReader(payload))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	if a.cfg.Tokens != nil {
		token, err := a.cfg.Tokens.Token(ctx, platformauth.S2SRequestOptions{TenantID: tenantID})
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := a.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	return resp.StatusCode, raw, err
}
