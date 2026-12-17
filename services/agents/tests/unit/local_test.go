package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"agents/internal/local"
)

// gateway plays LiteLLM: it keeps the last request and answers with the status and body a test sets.
type gateway struct {
	status  int
	body    string
	method  string
	path    string
	auth    string
	request map[string]any
}

func serveGateway(t *testing.T, g *gateway) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.method, g.path, g.auth = r.Method, r.URL.Path, r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		g.request = nil
		_ = json.Unmarshal(raw, &g.request)
		w.WriteHeader(g.status)
		_, _ = w.Write([]byte(g.body))
	}))
	t.Cleanup(server.Close)
	return server
}

func chatAnswer(content string) string {
	raw, _ := json.Marshal(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": content}}}})
	return string(raw)
}

func keyFile(t *testing.T, key string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(path, []byte(key+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLocalRunAsksForTheSchemaAndReturnsTheObject(t *testing.T) {
	g := &gateway{status: 200, body: chatAnswer(`{"domain":"backend"}`)}
	server := serveGateway(t, g)
	client := local.New(local.Config{URL: server.URL, KeyFile: keyFile(t, "sk-test"), MaxTokens: 300})

	out, err := client.Run(context.Background(), local.Request{System: "You classify.", Prompt: "Java developer", Schema: `{"type":"object"}`})
	if err != nil || string(out) != `{"domain":"backend"}` {
		t.Fatalf("run: %s %v", out, err)
	}
	equal(t, []string{g.method, g.path, g.auth}, []string{http.MethodPost, "/chat/completions", "Bearer sk-test"})
	equal(t, g.request["model"], "fast-alt")
	equal(t, g.request["max_tokens"], float64(300))
	messages := g.request["messages"].([]any)
	equal(t, messages[0], map[string]any{"role": "system", "content": "You classify."})
	equal(t, messages[1], map[string]any{"role": "user", "content": "Java developer"})
	format := g.request["response_format"].(map[string]any)
	equal(t, format["type"], "json_schema")
	equal(t, format["json_schema"], map[string]any{"name": "answer", "strict": true, "schema": map[string]any{"type": "object"}})

	if _, err := client.Run(context.Background(), local.Request{System: "s", Prompt: "p", Schema: "{}", Model: "fast"}); err != nil {
		t.Fatal(err)
	}
	equal(t, g.request["model"], "fast")
}

func TestLocalRunTakesAFencedObjectAndRefusesTheRest(t *testing.T) {
	for name, tc := range map[string]struct {
		content string
		ok      bool
	}{
		"plain":      {`{"a":1}`, true},
		"fenced":     {"```json\n{\"a\":1}\n```", true},
		"bare fence": {"```\n{\"a\":1}\n```", true},
		"prose":      {"Sure! Here you go.", false},
		"array":      {`[1,2]`, false},
		"cut off":    {`{"a":`, false},
		"empty":      {"", false},
	} {
		g := &gateway{status: 200, body: chatAnswer(tc.content)}
		client := local.New(local.Config{URL: serveGateway(t, g).URL})
		out, err := client.Run(context.Background(), local.Request{System: "s", Prompt: "p", Schema: "{}"})
		if tc.ok && (err != nil || string(out) != `{"a":1}`) {
			t.Errorf("%s: %s %v", name, out, err)
		}
		if !tc.ok && !errors.Is(err, local.ErrFailed) {
			t.Errorf("%s: %s %v", name, out, err)
		}
	}
	client := local.New(local.Config{URL: serveGateway(t, &gateway{status: 200, body: `{"choices":[]}`}).URL})
	if _, err := client.Run(context.Background(), local.Request{System: "s", Prompt: "p", Schema: "{}"}); !errors.Is(err, local.ErrFailed) {
		t.Errorf("no choice: %v", err)
	}
	if _, err := client.Run(context.Background(), local.Request{System: "s", Prompt: "p", Schema: "{"}); !errors.Is(err, local.ErrFailed) {
		t.Errorf("schema that is not JSON: %v", err)
	}
}

func TestLocalRunNamesAGatewayThatDoesNotAnswer(t *testing.T) {
	for status, want := range map[int]error{500: local.ErrUnavailable, 502: local.ErrUnavailable, 503: local.ErrUnavailable, 429: local.ErrUnavailable,
		400: local.ErrFailed, 401: local.ErrFailed, 404: local.ErrFailed} {
		client := local.New(local.Config{URL: serveGateway(t, &gateway{status: status, body: `{"error":"x"}`}).URL})
		if _, err := client.Run(context.Background(), local.Request{System: "s", Prompt: "p", Schema: "{}"}); !errors.Is(err, want) {
			t.Errorf("%d: %v", status, err)
		}
	}
}

func TestLocalRunFailsFastWhenTheLaptopsAreOff(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	url := server.URL
	server.Close()
	started := time.Now()
	client := local.New(local.Config{URL: url})
	if _, err := client.Run(context.Background(), local.Request{System: "s", Prompt: "p", Schema: "{}"}); !errors.Is(err, local.ErrUnavailable) {
		t.Fatalf("refused connection: %v", err)
	}
	if client.Reachable(context.Background()) {
		t.Error("a closed gateway is reachable")
	}
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Errorf("took %v, want under 3s", elapsed)
	}

	none := local.New(local.Config{})
	if none.Configured() || none.Reachable(context.Background()) {
		t.Error("no URL is configured")
	}
	if _, err := none.Run(context.Background(), local.Request{System: "s", Prompt: "p", Schema: "{}"}); !errors.Is(err, local.ErrUnavailable) {
		t.Errorf("no gateway: %v", err)
	}

	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { time.Sleep(300 * time.Millisecond) }))
	defer slow.Close()
	waiting := local.New(local.Config{URL: slow.URL, Deadline: 50 * time.Millisecond})
	if _, err := waiting.Run(context.Background(), local.Request{System: "s", Prompt: "p", Schema: "{}"}); !errors.Is(err, local.ErrUnavailable) {
		t.Errorf("a deadline: %v", err)
	}
}

func TestLocalKeyIsReadWhenUsed(t *testing.T) {
	g := &gateway{status: 200, body: chatAnswer(`{}`)}
	server := serveGateway(t, g)
	for name, path := range map[string]string{"missing": filepath.Join(t.TempDir(), "none"), "empty": keyFile(t, "")} {
		client := local.New(local.Config{URL: server.URL, KeyFile: path})
		if _, err := client.Run(context.Background(), local.Request{System: "s", Prompt: "p", Schema: "{}"}); !errors.Is(err, local.ErrUnavailable) {
			t.Errorf("%s key: %v", name, err)
		}
	}
	equal(t, g.auth, "")
	if _, err := local.New(local.Config{URL: server.URL}).Run(context.Background(), local.Request{System: "s", Prompt: "p", Schema: "{}"}); err != nil || g.auth != "" {
		t.Errorf("a gateway with no key: %v %q", err, g.auth)
	}
}

func TestLocalEmbedReturnsVectorsInOrder(t *testing.T) {
	g := &gateway{status: 200, body: `{"data":[{"index":1,"embedding":[0.3,0.4]},{"index":0,"embedding":[0.1,0.2]}]}`}
	client := local.New(local.Config{URL: serveGateway(t, g).URL, EmbedModel: "bge"})
	vectors, model, err := client.Embed(context.Background(), []string{"first", "second"})
	if err != nil || model != "bge" {
		t.Fatalf("embed: %v %q", err, model)
	}
	equal(t, vectors, [][]float32{{0.1, 0.2}, {0.3, 0.4}})
	equal(t, g.path, "/embeddings")
	equal(t, g.request["model"], "bge")
	equal(t, g.request["input"], []any{"first", "second"})

	for name, body := range map[string]string{
		"too few":      `{"data":[{"index":0,"embedding":[0.1]}]}`,
		"empty vector": `{"data":[{"index":0,"embedding":[]},{"index":1,"embedding":[0.1]}]}`,
		"not JSON":     `nope`,
	} {
		bad := local.New(local.Config{URL: serveGateway(t, &gateway{status: 200, body: body}).URL})
		if _, _, err := bad.Embed(context.Background(), []string{"a", "b"}); !errors.Is(err, local.ErrFailed) {
			t.Errorf("%s: %v", name, err)
		}
	}
	down := local.New(local.Config{URL: serveGateway(t, &gateway{status: 503, body: "off"}).URL})
	if _, _, err := down.Embed(context.Background(), []string{"a"}); !errors.Is(err, local.ErrUnavailable) {
		t.Errorf("a gateway that is down: %v", err)
	}
}

func TestLocalReachableAsksForTheModelList(t *testing.T) {
	g := &gateway{status: 200, body: `{"data":[]}`}
	client := local.New(local.Config{URL: serveGateway(t, g).URL})
	if !client.Reachable(context.Background()) || g.path != "/models" || g.method != http.MethodGet {
		t.Errorf("reachable: %s %s", g.method, g.path)
	}
	g.status = 401
	if client.Reachable(context.Background()) {
		t.Error("a gateway that refuses the key is not reachable")
	}
}

func TestLocalConfigFromEnv(t *testing.T) {
	for _, name := range []string{"LOCAL_LLM_URL", "LOCAL_LLM_KEY_FILE", "LOCAL_LLM_MODEL", "LOCAL_LLM_EMBED_MODEL", "LOCAL_LLM_DEADLINE", "LOCAL_LLM_MAX_TOKENS"} {
		t.Setenv(name, "")
	}
	cfg := local.ConfigFromEnv()
	equal(t, cfg, local.Config{Model: "fast-alt", EmbedModel: "embed", Deadline: local.DefaultDeadline, MaxTokens: local.DefaultMaxTokens})

	t.Setenv("LOCAL_LLM_URL", " http://llm.lan/v1/ ")
	t.Setenv("LOCAL_LLM_KEY_FILE", "/run/key")
	t.Setenv("LOCAL_LLM_MODEL", "fast")
	t.Setenv("LOCAL_LLM_EMBED_MODEL", "bge")
	t.Setenv("LOCAL_LLM_DEADLINE", "20s")
	t.Setenv("LOCAL_LLM_MAX_TOKENS", "512")
	equal(t, local.ConfigFromEnv(), local.Config{URL: "http://llm.lan/v1", KeyFile: "/run/key", Model: "fast", EmbedModel: "bge", Deadline: 20 * time.Second, MaxTokens: 512})

	t.Setenv("LOCAL_LLM_DEADLINE", "soon")
	t.Setenv("LOCAL_LLM_MAX_TOKENS", "-1")
	if cfg := local.ConfigFromEnv(); cfg.Deadline != local.DefaultDeadline || cfg.MaxTokens != local.DefaultMaxTokens {
		t.Errorf("bad values fall back: %+v", cfg)
	}
}

func TestLocalPausesAfterTheGatewayFails(t *testing.T) {
	var hits atomic.Int32
	var status atomic.Int32
	status.Store(http.StatusBadGateway)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(int(status.Load()))
		_, _ = w.Write([]byte(chatAnswer(`{}`)))
	}))
	t.Cleanup(server.Close)
	request := local.Request{System: "s", Prompt: "p", Schema: "{}"}
	client := local.New(local.Config{URL: server.URL, Cooldown: 100 * time.Millisecond})
	if _, err := client.Run(context.Background(), request); !errors.Is(err, local.ErrUnavailable) {
		t.Fatalf("a server error: %v", err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := client.Run(context.Background(), request); !errors.Is(err, local.ErrUnavailable) {
				t.Errorf("paused: %v", err)
			}
		})
	}
	wg.Wait()
	if client.Reachable(context.Background()) || hits.Load() != 1 {
		t.Fatalf("calls during the pause never reach the gateway: %d hits", hits.Load())
	}
	time.Sleep(150 * time.Millisecond)
	status.Store(http.StatusOK)
	if _, err := client.Run(context.Background(), request); err != nil || hits.Load() != 2 {
		t.Fatalf("after the pause the gateway is asked again: %v %d", err, hits.Load())
	}
	status.Store(http.StatusBadRequest)
	_, _ = client.Run(context.Background(), request)
	_, _ = client.Run(context.Background(), request)
	if hits.Load() != 4 {
		t.Fatalf("a success closes the pause and a client error opens none: %d hits", hits.Load())
	}

	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	off := local.New(local.Config{URL: closed.URL})
	if _, err := off.Run(context.Background(), request); !errors.Is(err, local.ErrUnavailable) {
		t.Fatalf("a refused dial: %v", err)
	}
	if _, err := off.Run(context.Background(), request); !errors.Is(err, local.ErrUnavailable) || !strings.Contains(err.Error(), "next try after") {
		t.Fatalf("a refused dial pauses the client: %v", err)
	}
}
