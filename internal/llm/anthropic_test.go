package llm

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// capture is what the fake server saw.
type capture struct {
	body   map[string]any
	raw    string
	header http.Header
}

func serve(t *testing.T, fixture string) (*Anthropic, *capture) {
	t.Helper()
	sse, err := os.ReadFile(filepath.Join("testdata", fixture))
	if err != nil {
		t.Fatal(err)
	}
	c := &capture{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		c.raw, c.header = string(b), r.Header.Clone()
		_ = json.Unmarshal(b, &c.body)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write(sse)
	}))
	t.Cleanup(srv.Close)
	return NewAnthropic(option.WithBaseURL(srv.URL), option.WithAPIKey("test"), option.WithMaxRetries(0)), c
}

func req() model.Request {
	schema := json.RawMessage(`{"type":"object","additionalProperties":false,"required":["p"],` +
		`"properties":{"p":{"type":"string"}}}`)
	return model.Request{
		Model: "claude-opus-5-5", Effort: "medium", MaxTokens: 64000,
		System: []string{"sys", "guard", "dynamic"}, StaticCount: 2,
		Tools: []model.ToolSpec{
			{Name: "shell", Description: "s", Schema: schema},
			{Name: "edit", Description: "e", Schema: schema},
		},
		Messages: []model.Message{{Role: model.RoleUser, Blocks: []model.Block{{Kind: model.BlockText, Text: "hi"}}}},
	}
}

func TestRequestShape(t *testing.T) {
	a, c := serve(t, "text.sse")
	if _, err := a.Stream(context.Background(), req(), func(string) {}); err != nil {
		t.Fatal(err)
	}
	tools := c.body["tools"].([]any)
	if tools[0].(map[string]any)["name"] != "edit" || tools[1].(map[string]any)["name"] != "shell" {
		t.Errorf("tools not sorted: %v", tools)
	}
	for _, tl := range tools {
		m := tl.(map[string]any)
		schema := m["input_schema"].(map[string]any)
		if m["strict"] != true || m["eager_input_streaming"] != true || schema["additionalProperties"] != false {
			t.Errorf("tool %v missing strict/eager/additionalProperties", m["name"])
		}
	}
	sys := c.body["system"].([]any)
	if _, ok := sys[1].(map[string]any)["cache_control"]; !ok || len(sys) != 3 {
		t.Errorf("cache_control not on last static system block: %v", sys)
	}
	if _, ok := sys[2].(map[string]any)["cache_control"]; !ok {
		t.Error("cache_control missing on last dynamic block (breakpoint 2)")
	}
	checks := map[string]bool{
		"top-level cache_control": c.body["cache_control"] != nil,
		"adaptive thinking":       c.body["thinking"].(map[string]any)["type"] == "adaptive",
		"effort medium":           c.body["output_config"].(map[string]any)["effort"] == "medium",
		"max_tokens 64000":        c.body["max_tokens"] == float64(64000),
		"fallbacks default":       c.body["fallbacks"] == "default",
		"stream true":             c.body["stream"] == true,
		"fallback beta header":    strings.Contains(c.header.Get("anthropic-beta"), "server-side-fallback-2026-07-01"),
	}
	for name, ok := range checks {
		if !ok {
			t.Errorf("%s: failed; body %s", name, c.raw)
		}
	}
}

func TestStreamText(t *testing.T) {
	a, _ := serve(t, "text.sse")
	var got strings.Builder
	resp, err := a.Stream(context.Background(), req(), func(s string) { got.WriteString(s) })
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != "Hello world" || resp.Stop != model.StopEndTurn {
		t.Fatalf("text %q stop %v", got.String(), resp.Stop)
	}
	if resp.Usage != (model.Usage{Input: 10, Output: 12, CacheRead: 900, CacheWrite: 50}) {
		t.Fatalf("usage %+v", resp.Usage)
	}
	blocks := resp.Message.Blocks
	if len(blocks) != 2 || blocks[0].Kind != model.BlockThinking || blocks[1].Text != "Hello world" {
		t.Fatalf("blocks %+v", blocks)
	}
	if len(blocks[0].Raw) == 0 || len(blocks[1].Raw) == 0 {
		t.Fatal("assistant blocks must carry Raw")
	}
}

func TestAssistantRawResentVerbatim(t *testing.T) {
	a, _ := serve(t, "text.sse")
	first, err := a.Stream(context.Background(), req(), func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	b, c := serve(t, "text.sse")
	r := req()
	r.Messages = append(r.Messages, first.Message,
		model.Message{Role: model.RoleUser, Blocks: []model.Block{{Kind: model.BlockText, Text: "more"}}})
	if _, err := b.Stream(context.Background(), r, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(c.raw, `"signature":"sig123"`) || !strings.Contains(c.raw, `"type":"thinking"`) {
		t.Fatalf("thinking block not resent: %s", c.raw)
	}
}

func TestStreamToolUse(t *testing.T) {
	a, _ := serve(t, "tool_use.sse")
	resp, err := a.Stream(context.Background(), req(), func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	b := resp.Message.Blocks
	if resp.Stop != model.StopToolUse || len(b) != 1 || b[0].Kind != model.BlockToolUse ||
		b[0].ToolID != "toolu_1" || b[0].ToolName != "read" || string(b[0].Input) != `{"path":"a.go"}` {
		t.Fatalf("resp %+v", resp)
	}
}

func TestToolResultSent(t *testing.T) {
	a, c := serve(t, "text.sse")
	r := req()
	r.Messages = append(r.Messages, model.Message{Role: model.RoleUser, Blocks: []model.Block{
		{Kind: model.BlockToolResult, ToolID: "toolu_1", Text: "boom", IsError: true},
	}})
	if _, err := a.Stream(context.Background(), r, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(c.raw, `"tool_use_id":"toolu_1"`) || !strings.Contains(c.raw, `"is_error":true`) {
		t.Fatalf("tool_result not sent: %s", c.raw)
	}
}

func TestStreamRefusal(t *testing.T) {
	a, _ := serve(t, "refusal.sse")
	resp, err := a.Stream(context.Background(), req(), func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Stop != model.StopRefusal || resp.RefusalCategory != "cyber" {
		t.Fatalf("resp %+v", resp)
	}
}
