package llm

import (
	"context"
	"strings"
	"testing"
)

// After a mid-stream fallback, blocks of the declined attempt before the last fallback
// block are not run and not echoed (API rule); text and the fallback block stay.
func TestMidStreamFallbackDropsDeclinedBlocks(t *testing.T) {
	a, _ := serve(t, "fallback.sse")
	resp, err := a.Stream(context.Background(), req(), func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, b := range resp.Message.Blocks {
		kinds = append(kinds, b.Kind.String()+":"+b.ToolID+string(b.Raw[:min(len(b.Raw), 18)]))
	}
	got := strings.Join(kinds, " | ")
	if strings.Contains(got, "toolu_declined") || strings.Contains(got, "thinking") {
		t.Fatalf("declined blocks kept: %s", got)
	}
	if len(resp.Message.Blocks) != 3 || !strings.Contains(string(resp.Message.Blocks[1].Raw), `"type":"fallback"`) ||
		resp.Message.Blocks[2].ToolID != "toolu_ok" {
		t.Fatalf("blocks after boundary or fallback block missing: %s", got)
	}
	if resp.Message.Blocks[0].Text != "partial " {
		t.Fatalf("text before boundary must stay: %+v", resp.Message.Blocks[0])
	}
}

func TestLegacyModelsGetNoAdaptiveThinking(t *testing.T) {
	for _, tt := range []struct {
		model             string
		adaptive, fallbak bool
	}{
		{"claude-opus-5-5", true, true},
		{"claude-fable-5-2", true, true},
		{"claude-sonnet-4-6", true, false},
		{"claude-haiku-5-5", true, false},
		{"claude-haiku-4-5", false, false},
		{"claude-opus-4-1", false, false},
		{"claude-3-7-sonnet-latest", false, false},
		{"some-future-model", true, false},
	} {
		a, c := serve(t, "text.sse")
		r := req()
		r.Model = tt.model
		if _, err := a.Stream(context.Background(), r, func(string) {}); err != nil {
			t.Fatal(err)
		}
		_, hasThinking := c.body["thinking"]
		_, hasEffort := c.body["output_config"]
		_, hasFallbacks := c.body["fallbacks"]
		if hasThinking != tt.adaptive || hasEffort != tt.adaptive || hasFallbacks != tt.fallbak {
			t.Errorf("%s: thinking=%v effort=%v fallbacks=%v", tt.model, hasThinking, hasEffort, hasFallbacks)
		}
	}
}
