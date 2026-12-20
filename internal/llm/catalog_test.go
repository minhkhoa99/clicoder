package llm

import (
	"clicoder/internal/model"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func extraRouter(extra map[string]Endpoint, env map[string]string) *Router {
	return &Router{HTTP: &http.Client{}, Getenv: func(k string) string { return env[k] }, Extra: extra}
}

func TestRouterExtraProvider(t *testing.T) {
	srv, c := serveChat(t, "openai_tool.sse", http.StatusOK)
	q := req()
	q.Model = "ollama/qwen3:8b"
	r := extraRouter(map[string]Endpoint{"ollama": {URL: srv.URL}}, nil)
	if _, err := r.Stream(context.Background(), q, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if c.body["model"] != "qwen3:8b" || c.header.Get("Authorization") != "" {
		t.Fatalf("model %v auth %q", c.body["model"], c.header.Get("Authorization"))
	}
}

func TestRouterExtraOverridesURL(t *testing.T) {
	srv, c := serveChat(t, "openai_tool.sse", http.StatusOK)
	q := req()
	q.Model = "openai/gpt-5"
	r := extraRouter(map[string]Endpoint{"openai": {URL: srv.URL}}, map[string]string{"OPENAI_API_KEY": "k"})
	if _, err := r.Stream(context.Background(), q, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if c.header.Get("Authorization") != "Bearer k" {
		t.Fatalf("auth %q", c.header.Get("Authorization"))
	}
}

func TestRouterExtraNeedsKey(t *testing.T) {
	q := req()
	q.Model = "or/m"
	r := extraRouter(map[string]Endpoint{"or": {URL: "http://x", KeyEnv: "OR_KEY"}}, nil)
	if _, err := r.Stream(context.Background(), q, func(string) {}); !errors.Is(err, ErrNoKey) {
		t.Fatal(err)
	}
}

func TestModels(t *testing.T) {
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		if r.URL.Path != "/v1/models" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("no"))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"b"},{"id":"a"}]}`))
	}))
	t.Cleanup(srv.Close)
	got, err := OpenAI{BaseURL: srv.URL + "/v1/", HTTP: srv.Client()}.Models(context.Background())
	if err != nil || !slices.Equal(got, []string{"a", "b"}) || auth != "" {
		t.Fatal(got, err, auth)
	}
	if _, err := (OpenAI{BaseURL: srv.URL, Key: "k", HTTP: srv.Client()}).Models(context.Background()); err == nil ||
		!strings.Contains(err.Error(), "401") || auth != "Bearer k" {
		t.Fatal(err, auth)
	}
}

func TestChoices(t *testing.T) {
	extra := map[string]Endpoint{
		"ollama": {URL: "u", Models: []string{"q"}},
		"or":     {URL: "u", KeyEnv: "OR_KEY", Models: []string{"m"}},
	}
	got := Choices(extra, func(string) string { return "" })
	for _, want := range []model.ModelChoice{
		{ID: "claude-opus-5-5", Provider: "Anthropic"},
		{ID: "ollama/q", Provider: "ollama"},
		{ID: "or/m", Provider: "or", NoKey: "OR_KEY"},
	} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %+v in %+v", want, got)
		}
	}
	got = Choices(extra, func(k string) string { return map[string]string{"OR_KEY": "x"}[k] })
	if !slices.Contains(got, model.ModelChoice{ID: "or/m", Provider: "or"}) {
		t.Fatal(got)
	}
}
