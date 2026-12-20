package llm

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// A config.json base URL beats the *_BASE_URL env var, so /connect's model list and the turns use one server.
func TestExtraURLBeatsEnv(t *testing.T) {
	srv, c := serveChat(t, "openai_tool.sse", http.StatusOK)
	q := req()
	q.Model = "openai/gpt-5"
	env := map[string]string{"OPENAI_API_KEY": "k", "OPENAI_BASE_URL": "http://127.0.0.1:9"}
	r := extraRouter(map[string]Endpoint{"openai": {URL: srv.URL}}, env)
	_, err := r.Stream(context.Background(), q, func(string) {})
	if err != nil || c.header.Get("Authorization") != "Bearer k" {
		t.Fatal(err)
	}
}

func TestUnknownProviderText(t *testing.T) {
	msg := ErrUnknownProvider.Error()
	if !strings.Contains(msg, "config.json") || strings.HasPrefix(msg, "unknown provider; add it with /connect") {
		t.Fatal(ErrUnknownProvider)
	}
}
