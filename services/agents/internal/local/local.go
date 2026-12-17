// Package local runs a request on a model the owner hosts: an OpenAI-compatible gateway (LiteLLM, in front of Ollama)
// on the home network. It answers with the same structured output Claude gives, and fails fast when the gateway is off,
// so a caller can fall back to its rules or to Claude.
//
// The gateway's key is read from its file at the point of use and never logged.
package local

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Defaults of the configuration (docs/local-llm-setup.md).
const (
	DefaultModel      = "fast-alt"
	DefaultEmbedModel = "embed"
	DefaultDeadline   = 90 * time.Second
	DefaultMaxTokens  = 2048
	// DefaultCooldown is how long the client answers ErrUnavailable without calling, after the gateway could not be
	// dialled or answered a server error.
	DefaultCooldown = 60 * time.Second
	// dialTimeout is how long a laptop that is off or out of reach may hold a run: the run fails after it.
	dialTimeout    = 2 * time.Second
	statusDeadline = 3 * time.Second
	maxAnswer      = 4 << 20
	maxBodyShown   = 300
)

// Config says where the gateway is and what to ask it for. A Config with no URL is a service with no local model.
type Config struct {
	URL        string
	KeyFile    string
	Model      string
	EmbedModel string
	Deadline   time.Duration
	MaxTokens  int
	Cooldown   time.Duration
}

// ConfigFromEnv reads LOCAL_LLM_URL (the gateway's /v1 address), LOCAL_LLM_KEY_FILE, LOCAL_LLM_MODEL,
// LOCAL_LLM_EMBED_MODEL, LOCAL_LLM_DEADLINE (a Go duration) and LOCAL_LLM_MAX_TOKENS.
func ConfigFromEnv() Config {
	cfg := Config{
		URL:        strings.TrimRight(strings.TrimSpace(os.Getenv("LOCAL_LLM_URL")), "/"),
		KeyFile:    strings.TrimSpace(os.Getenv("LOCAL_LLM_KEY_FILE")),
		Model:      envOr("LOCAL_LLM_MODEL", DefaultModel),
		EmbedModel: envOr("LOCAL_LLM_EMBED_MODEL", DefaultEmbedModel),
		Deadline:   DefaultDeadline,
		MaxTokens:  DefaultMaxTokens,
	}
	if parsed, err := time.ParseDuration(strings.TrimSpace(os.Getenv("LOCAL_LLM_DEADLINE"))); err == nil && parsed > 0 {
		cfg.Deadline = parsed
	}
	if parsed, err := strconv.Atoi(strings.TrimSpace(os.Getenv("LOCAL_LLM_MAX_TOKENS"))); err == nil && parsed > 0 {
		cfg.MaxTokens = parsed
	}
	return cfg
}

func envOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

// Failures of a run.
var (
	// ErrUnavailable: no gateway is configured, or it did not answer: off, unreachable, timed out, or erroring. The
	// caller keeps its rules or asks Claude.
	ErrUnavailable = errors.New("local: model unavailable")
	// ErrFailed: the gateway answered, and the answer is unusable: refused, or not an object.
	ErrFailed = errors.New("local: run failed")
)

// Request is one run: the system prompt, the prompt, the JSON schema of the answer and, optionally, the gateway alias.
type Request struct {
	System string
	Prompt string
	Schema string
	Model  string
}

// Client calls the gateway.
type Client struct {
	cfg  Config
	http *http.Client

	mu        sync.Mutex
	openUntil time.Time
}

func New(cfg Config) *Client {
	cfg.Deadline = cmp.Or(positive(cfg.Deadline), DefaultDeadline)
	if cfg.MaxTokens <= 0 {
		cfg.MaxTokens = DefaultMaxTokens
	}
	cfg.Cooldown = cmp.Or(positive(cfg.Cooldown), DefaultCooldown)
	cfg.Model = cmp.Or(cfg.Model, DefaultModel)
	cfg.EmbedModel = cmp.Or(cfg.EmbedModel, DefaultEmbedModel)
	transport := &http.Transport{DialContext: (&net.Dialer{Timeout: dialTimeout}).DialContext, ResponseHeaderTimeout: cfg.Deadline}
	return &Client{cfg: cfg, http: &http.Client{Transport: transport}}
}

func positive(d time.Duration) time.Duration {
	if d < 0 {
		return 0
	}
	return d
}

// Configured reports whether a gateway address is set.
func (c *Client) Configured() bool { return c.cfg.URL != "" }

// Model is the alias a run gets when it names none.
func (c *Client) Model() string { return c.cfg.Model }

// EmbedModel is the alias an embedding uses.
func (c *Client) EmbedModel() string { return c.cfg.EmbedModel }

// Reachable reports whether the gateway answers its model list now.
func (c *Client) Reachable(ctx context.Context) bool {
	if !c.Configured() {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, statusDeadline)
	defer cancel()
	code, _, err := c.call(ctx, http.MethodGet, "/models", nil)
	return err == nil && code == http.StatusOK
}

// Run sends the request and returns the structured output, an object the gateway held to the schema.
func (c *Client) Run(ctx context.Context, req Request) (json.RawMessage, error) {
	if !json.Valid([]byte(req.Schema)) {
		return nil, fmt.Errorf("%w: the schema is not JSON", ErrFailed)
	}
	payload, err := json.Marshal(map[string]any{
		"model": cmp.Or(req.Model, c.cfg.Model),
		"messages": []map[string]string{
			{"role": "system", "content": req.System},
			{"role": "user", "content": req.Prompt},
		},
		"max_tokens": c.cfg.MaxTokens,
		"response_format": map[string]any{
			"type":        "json_schema",
			"json_schema": map[string]any{"name": "answer", "strict": true, "schema": json.RawMessage(req.Schema)},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	ctx, cancel := context.WithTimeout(ctx, c.cfg.Deadline)
	defer cancel()
	code, body, err := c.call(ctx, http.MethodPost, "/chat/completions", payload)
	if err != nil {
		return nil, err
	}
	if code != http.StatusOK {
		return nil, statusError(code, body)
	}
	var answer struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(body, &answer) != nil || len(answer.Choices) == 0 {
		return nil, fmt.Errorf("%w: no choice in the answer", ErrFailed)
	}
	output := unfence(answer.Choices[0].Message.Content)
	if len(output) == 0 || output[0] != '{' || !json.Valid(output) {
		return nil, fmt.Errorf("%w: no structured output", ErrFailed)
	}
	return output, nil
}

// Embed turns each text into a vector, in the order given, and returns the model that made them.
func (c *Client) Embed(ctx context.Context, texts []string) ([][]float32, string, error) {
	payload, err := json.Marshal(map[string]any{"model": c.cfg.EmbedModel, "input": texts})
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrFailed, err)
	}
	ctx, cancel := context.WithTimeout(ctx, c.cfg.Deadline)
	defer cancel()
	code, body, err := c.call(ctx, http.MethodPost, "/embeddings", payload)
	if err != nil {
		return nil, "", err
	}
	if code != http.StatusOK {
		return nil, "", statusError(code, body)
	}
	var answer struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &answer) != nil || len(answer.Data) != len(texts) {
		return nil, "", fmt.Errorf("%w: expected %d vectors", ErrFailed, len(texts))
	}
	sort.SliceStable(answer.Data, func(i, j int) bool { return answer.Data[i].Index < answer.Data[j].Index })
	vectors := make([][]float32, len(texts))
	for i, item := range answer.Data {
		if len(item.Embedding) == 0 {
			return nil, "", fmt.Errorf("%w: an empty vector", ErrFailed)
		}
		vectors[i] = item.Embedding
	}
	return vectors, c.cfg.EmbedModel, nil
}

// statusError names a gateway's refusal: a server error or an overload is unavailability, anything else a failed run.
func statusError(code int, body []byte) error {
	shown := strings.TrimSpace(string(body[:min(len(body), maxBodyShown)]))
	if code >= http.StatusInternalServerError || code == http.StatusTooManyRequests {
		return fmt.Errorf("%w: the gateway answered %d %s", ErrUnavailable, code, shown)
	}
	return fmt.Errorf("%w: the gateway answered %d %s", ErrFailed, code, shown)
}

// unfence is a model's answer without the Markdown code fence some models wrap a JSON object in.
func unfence(content string) []byte {
	text := strings.TrimSpace(content)
	if strings.HasPrefix(text, "```") {
		text = strings.TrimPrefix(text, "```")
		text = strings.TrimPrefix(text, "json")
		text = strings.TrimSuffix(strings.TrimSpace(text), "```")
	}
	return []byte(strings.TrimSpace(text))
}

func (c *Client) call(ctx context.Context, method, path string, payload []byte) (int, []byte, error) {
	if !c.Configured() {
		return 0, nil, fmt.Errorf("%w: no gateway is configured", ErrUnavailable)
	}
	if until, open := c.open(); open {
		return 0, nil, fmt.Errorf("%w: the gateway failed, next try after %s", ErrUnavailable, until.UTC().Format(time.RFC3339))
	}
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.URL+path, body)
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.cfg.KeyFile != "" {
		key, err := os.ReadFile(c.cfg.KeyFile)
		if err != nil || strings.TrimSpace(string(key)) == "" {
			return 0, nil, fmt.Errorf("%w: the gateway key is not installed", ErrUnavailable)
		}
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(key)))
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if dialFailed(err) {
			c.trip()
		}
		return 0, nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusInternalServerError {
		c.trip()
	} else {
		c.close()
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return resp.StatusCode, raw, nil
}

func dialFailed(err error) bool {
	var op *net.OpError
	return errors.As(err, &op) && op.Op == "dial"
}

func (c *Client) open() (time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.openUntil, time.Now().Before(c.openUntil)
}

func (c *Client) trip() {
	c.mu.Lock()
	c.openUntil = time.Now().Add(c.cfg.Cooldown)
	c.mu.Unlock()
}

func (c *Client) close() {
	c.mu.Lock()
	c.openUntil = time.Time{}
	c.mu.Unlock()
}
