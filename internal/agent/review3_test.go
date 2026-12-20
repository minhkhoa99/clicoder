package agent

import (
	"clicoder/internal/hook"
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"testing"
)

// recordTool records whether it ran.
type recordTool struct {
	name string
	ran  *bool
}

func (r recordTool) Spec() model.ToolSpec { return fakeTool{name: r.name}.Spec() }

// recordAdapter gives recordTool the Tool interface's Run signature.
type recordAdapter struct{ recordTool }

func (r recordAdapter) Run(_ context.Context, _ json.RawMessage) (string, error) {
	*r.ran = true
	return "ok", nil
}

func TestCancelDuringPreToolSkipsRun(t *testing.T) {
	ran := false
	ctx, cancel := context.WithCancel(context.Background())
	a, _ := newAgent(t, &fakeProvider{resps: []model.Response{toolUses("t1")}}, recordAdapter{recordTool{"read", &ran}})
	a.Hooks = &hook.Bus{}
	a.Hooks.On(hook.PreTool, func(context.Context, hook.Payload) hook.Result { cancel(); return hook.Result{} })
	_, _ = a.Turn(ctx, "q")
	if ran || lastResult(a).Text != "cancelled" {
		t.Fatalf("ran %v, result %+v", ran, lastResult(a))
	}
}

func TestTurnEndBlockAfterEmptyReply(t *testing.T) {
	empty := model.Response{Stop: model.StopEndTurn, Message: model.Message{Role: model.RoleAssistant}}
	p := &fakeProvider{resps: []model.Response{empty, text("a"), text("b"), text("c")}}
	a, _, _ := hooked(t, p, on{hook.TurnEnd, func(context.Context, hook.Payload) hook.Result {
		return hook.Result{Block: true, Reason: "more"}
	}})
	a.Env = func() string { return "E" }
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	checkSystemPlacement(t, a.History)
}

func TestChildHooksKnowParentAndNeverNudge(t *testing.T) {
	var parents []string
	p := &fakeProvider{resps: []model.Response{taskCall("explore", "go"), text("found"), text("done")}}
	a, _, _ := taskAgent(t, p, explore)
	a.Hooks = &hook.Bus{}
	a.Hooks.On(hook.TurnEnd, func(_ context.Context, pl hook.Payload) hook.Result {
		parents = append(parents, pl.Parent)
		return hook.Result{Block: pl.Parent != "", Reason: "child keep going"}
	})
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	if len(p.reqs) != 3 || len(parents) != 2 || parents[0] != "parent" || parents[1] != "" {
		t.Fatalf("%d requests, turn-end parents %q", len(p.reqs), parents)
	}
}

func TestPipedTestNotCounted(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{shellCall("t1", "go test ./... | Select-Object -Last 5"), text("ok")}}
	a, _, _ := hooked(t, p, on{}, "exit 0\nok")
	a.Cfg.Test = []string{"go test*"}
	res, err := a.Turn(context.Background(), "q")
	if err != nil || res.Test != model.TestNone {
		t.Fatalf("test %v, err %v", res.Test, err)
	}
}
