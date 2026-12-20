package llm

import (
	"clicoder/internal/model"
	"context"
	"strings"
	"testing"
)

func text(role model.Role, s string) model.Message {
	return model.Message{Role: role, Blocks: []model.Block{{Kind: model.BlockText, Text: s}}}
}

func send(t *testing.T, r model.Request) *capture {
	t.Helper()
	a, c := serve(t, "text.sse")
	if _, err := a.Stream(context.Background(), r, func(string) {}); err != nil {
		t.Fatal(err)
	}
	return c
}

func cached(c *capture) []int {
	var at []int
	for i, s := range c.body["system"].([]any) {
		if _, ok := s.(map[string]any)["cache_control"]; ok {
			at = append(at, i)
		}
	}
	return at
}

func TestTwoCacheBreakpoints(t *testing.T) {
	r := req()
	r.System, r.StaticCount = []string{"a", "b", "c", "d"}, 3
	if got := cached(send(t, r)); len(got) != 2 || got[0] != 2 || got[1] != 3 {
		t.Fatalf("breakpoints at %v, want [2 3]", got)
	}
	r.StaticCount = 4
	if got := cached(send(t, r)); len(got) != 1 || got[0] != 3 {
		t.Fatalf("breakpoints at %v, want [3]", got)
	}
}

func TestSystemMessageOnSupportedModel(t *testing.T) {
	r := req()
	r.Messages = append(r.Messages, text(model.RoleSystem, "env"))
	msgs := send(t, r).body["messages"].([]any)
	last := msgs[len(msgs)-1].(map[string]any)
	content := last["content"].([]any)[0].(map[string]any)
	if last["role"] != "system" || content["type"] != "text" || content["text"] != "env" || len(msgs) != 2 {
		t.Fatalf("messages = %v", msgs)
	}
}

func TestSystemMessageFoldedOnOlderModel(t *testing.T) {
	r := req()
	r.Model = "claude-sonnet-5"
	r.Messages = append(r.Messages, text(model.RoleSystem, "env"))
	c := send(t, r)
	if strings.Contains(c.raw, `"role":"system"`) {
		t.Fatal("role system sent to a model without it")
	}
	msgs := c.body["messages"].([]any)
	blocks := msgs[len(msgs)-1].(map[string]any)["content"].([]any)
	got := blocks[len(blocks)-1].(map[string]any)["text"]
	if len(msgs) != 1 || got != "<system-reminder>\nenv\n</system-reminder>" {
		t.Fatalf("messages = %v", msgs)
	}
}

func TestSystemMessageMustFollowUser(t *testing.T) {
	r := req()
	r.Messages = []model.Message{text(model.RoleSystem, "env")}
	a, _ := serve(t, "text.sse")
	if _, err := a.Stream(context.Background(), r, func(string) {}); err == nil {
		t.Fatal("system message first: no error")
	}
}

func TestTaskBudget(t *testing.T) {
	r := req()
	r.TaskBudget = 50000
	c := send(t, r)
	tb, _ := c.body["output_config"].(map[string]any)["task_budget"].(map[string]any)
	if tb["type"] != "tokens" || tb["total"] != float64(50000) {
		t.Fatalf("task_budget = %v", tb)
	}
	if !strings.Contains(c.header.Get("anthropic-beta"), "task-budgets-2026-03-13") {
		t.Fatalf("beta = %q", c.header.Get("anthropic-beta"))
	}
	c = send(t, req())
	if strings.Contains(c.raw, "task_budget") || strings.Contains(c.header.Get("anthropic-beta"), "task-budgets") {
		t.Fatal("task budget sent when off")
	}
}

func TestMidSystemModels(t *testing.T) {
	for m, want := range map[string]bool{
		"claude-opus-5-5": true, "claude-opus-4-8": true, "claude-sonnet-5-5": true, "claude-haiku-5-5": true,
		"claude-fable-5-2": true, "claude-mythos-5": true, "claude-opus-5": true,
		"claude-sonnet-5": false, "claude-opus-4-6": false, "claude-haiku-4-5": false, "gpt-x": false,
	} {
		if got := midSystem(m); got != want {
			t.Errorf("midSystem(%q) = %v, want %v", m, got, want)
		}
	}
}

func TestTaskBudgetOnlyWhereSupported(t *testing.T) {
	for m, want := range map[string]bool{
		"claude-opus-5-5": true, "claude-opus-4-7": true, "claude-sonnet-5-5": true, "claude-haiku-5-5": true,
		"claude-fable-5": true, "claude-sonnet-5": false, "claude-sonnet-4-6": false, "claude-opus-4-6": false,
	} {
		r := req()
		r.Model, r.TaskBudget = m, 50000
		if got := strings.Contains(send(t, r).raw, "task_budget"); got != want {
			t.Errorf("%s: task_budget sent = %v, want %v", m, got, want)
		}
	}
}

func TestTaskBudgetRemaining(t *testing.T) {
	r := req()
	r.TaskBudget, r.TaskRemaining = 50000, 12000
	tb, _ := send(t, r).body["output_config"].(map[string]any)["task_budget"].(map[string]any)
	if tb["remaining"] != float64(12000) || tb["total"] != float64(50000) {
		t.Fatalf("task_budget = %v", tb)
	}
}
