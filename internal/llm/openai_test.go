package llm

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// serveChat fakes a chat completions endpoint; it records the request body and path.
func serveChat(t *testing.T, fixture string, status int) (*httptest.Server, *capture) {
	t.Helper()
	sse, err := os.ReadFile(filepath.Join("testdata", fixture))
	if err != nil {
		t.Fatal(err)
	}
	c := &capture{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		c.raw, c.header = r.URL.Path+" "+string(b), r.Header.Clone()
		_ = json.Unmarshal(b, &c.body)
		w.WriteHeader(status)
		_, _ = w.Write(sse)
	}))
	t.Cleanup(srv.Close)
	return srv, c
}

func router(url string) *Router {
	env := map[string]string{"DEEPSEEK_API_KEY": "k", "DEEPSEEK_BASE_URL": url}
	return &Router{HTTP: &http.Client{}, Getenv: func(k string) string { return env[k] }}
}

func TestOpenAIStream(t *testing.T) {
	srv, c := serveChat(t, "openai_tool.sse", http.StatusOK)
	r := req()
	r.Model = "deepseek/deepseek-chat"
	var streamed strings.Builder
	resp, err := router(srv.URL).Stream(context.Background(), r, func(s string) { streamed.WriteString(s) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(c.raw, "/chat/completions ") || c.body["model"] != "deepseek-chat" {
		t.Errorf("path/model: %.60s", c.raw)
	}
	if c.header.Get("Authorization") != "Bearer k" {
		t.Errorf("auth = %q", c.header.Get("Authorization"))
	}
	if streamed.String() != "Let me look." || resp.Stop != model.StopToolUse {
		t.Errorf("text %q stop %v", streamed.String(), resp.Stop)
	}
	want := model.Usage{Input: 40, Output: 7, CacheRead: 60}
	if resp.Usage != want {
		t.Errorf("usage = %+v", resp.Usage)
	}
	b := resp.Message.Blocks
	if len(b) != 3 || b[1].ToolID != "call_a" || string(b[1].Input) != `{"path":"x.go"}` {
		t.Fatalf("blocks = %+v", b)
	}
	if string(b[2].Input) != `{"invalid_json_arguments":"oops"}` {
		t.Errorf("bad args kept as %s", b[2].Input)
	}
}

func TestChatBody(t *testing.T) {
	msgs := []model.Message{
		{Role: model.RoleUser, Blocks: []model.Block{{Kind: model.BlockText, Text: "hi"}}},
		{Role: model.RoleAssistant, Blocks: []model.Block{
			{Kind: model.BlockThinking, Raw: json.RawMessage(`{}`)},
			{Kind: model.BlockToolUse, ToolID: "t1", ToolName: "read", Input: json.RawMessage(`{"path":"a"}`)},
		}},
		{Role: model.RoleUser, Blocks: []model.Block{
			{Kind: model.BlockToolResult, ToolID: "t1", Text: "nope", IsError: true},
			{Kind: model.BlockText, Text: "also"},
		}},
		{Role: model.RoleSystem, Blocks: []model.Block{{Kind: model.BlockText, Text: "env"}}},
	}
	r := req()
	r.Messages = msgs
	got, err := json.Marshal(chatBody(r).Messages)
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"role":"system","content":"sys\n\nguard\n\ndynamic"},{"role":"user","content":"hi"},` +
		`{"role":"assistant","tool_calls":[{"id":"t1","type":"function","function":{"name":"read",` +
		`"arguments":"{\"path\":\"a\"}"}}]},{"role":"tool","content":"error: nope","tool_call_id":"t1"},` +
		`{"role":"user","content":"also"},{"role":"system","content":"env"}]`
	if string(got) != want {
		t.Errorf("messages\n got %s\nwant %s", got, want)
	}
}

func TestRouterErrors(t *testing.T) {
	r := &Router{Getenv: func(string) string { return "" }}
	tests := []struct {
		model string
		want  error
	}{
		{"nope/x", ErrUnknownProvider},
		{"openai/gpt-5", ErrNoKey},
	}
	for _, tt := range tests {
		q := req()
		q.Model = tt.model
		if _, err := r.Stream(context.Background(), q, func(string) {}); !errors.Is(err, tt.want) {
			t.Errorf("%s: err = %v, want %v", tt.model, err, tt.want)
		}
	}
}

func TestOpenAIHTTPError(t *testing.T) {
	srv, _ := serveChat(t, "openai_tool.sse", http.StatusUnauthorized)
	q := req()
	q.Model = "deepseek/x"
	_, err := router(srv.URL).Stream(context.Background(), q, func(string) {})
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("err = %v", err)
	}
}

func TestOpenAIGeminiParallelCalls(t *testing.T) {
	srv, _ := serveChat(t, "gemini_tools.sse", http.StatusOK)
	q := req()
	q.Model = "deepseek/x"
	resp, err := router(srv.URL).Stream(context.Background(), q, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	b := resp.Message.Blocks
	if resp.Stop != model.StopToolUse || len(b) != 2 || b[0].ToolID != "g1" || string(b[1].Input) != `{"path":"b"}` ||
		b[1].ToolName != "read" {
		t.Errorf("stop %v blocks %+v", resp.Stop, b)
	}
}
