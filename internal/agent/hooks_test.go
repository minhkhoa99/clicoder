package agent

import (
	"clicoder/internal/hook"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// shellCall is a model reply that runs one shell command.
func shellCall(id, cmd string) model.Response {
	in, _ := json.Marshal(map[string]string{"command": cmd})
	return model.Response{Stop: model.StopToolUse, Message: model.Message{Role: model.RoleAssistant, Blocks: []model.Block{
		{Kind: model.BlockToolUse, ToolID: id, ToolName: "shell", Input: in},
	}}}
}

// seqTool returns its outputs in order and records the inputs it ran with.
type seqTool struct {
	name string
	outs []string
	ins  *[]string
}

func (s *seqTool) Spec() model.ToolSpec {
	return model.ToolSpec{Name: s.name, Description: "fake", Schema: json.RawMessage(`{}`)}
}

func (s *seqTool) Run(_ context.Context, in json.RawMessage) (string, error) {
	*s.ins = append(*s.ins, string(in))
	out := s.outs[0]
	if len(s.outs) > 1 {
		s.outs = s.outs[1:]
	}
	return out, nil
}

// on is one hook handler to register; a nil h registers nothing.
type on struct {
	n hook.Name
	h hook.Handler
}

func hooked(t *testing.T, p *fakeProvider, o on, outs ...string) (*Agent, string, *[]string) {
	t.Helper()
	var ins []string
	a, path := newAgent(t, p, &seqTool{name: "shell", outs: append(outs, "exit 0\n"), ins: &ins})
	a.Hooks = &hook.Bus{}
	if o.h != nil {
		a.Hooks.On(o.n, o.h)
	}
	return a, path, &ins
}

func lastResult(a *Agent) model.Block {
	for i := len(a.History) - 1; i >= 0; i-- {
		for _, b := range a.History[i].Blocks {
			if b.Kind == model.BlockToolResult {
				return b
			}
		}
	}
	return model.Block{}
}

func TestPreToolBlock(t *testing.T) {
	block := func(context.Context, hook.Payload) hook.Result { return hook.Result{Block: true, Reason: "nope"} }
	p := &fakeProvider{resps: []model.Response{shellCall("t1", "ls"), text("ok")}}
	a, _, ins := hooked(t, p, on{hook.PreTool, block})
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	if r := lastResult(a); len(*ins) != 0 || !r.IsError || r.Text != "blocked by hook: nope" {
		t.Fatalf("ran %v, result %+v", *ins, r)
	}
}

func TestPreToolInputThenPolicy(t *testing.T) {
	rewrite := func(context.Context, hook.Payload) hook.Result {
		return hook.Result{Input: json.RawMessage(`{"command":"rm -rf x"}`)}
	}
	p := &fakeProvider{resps: []model.Response{shellCall("t1", "git status"), text("ok")}}
	a, _, ins := hooked(t, p, on{hook.PreTool, rewrite})
	a.Cfg.Deny = []string{"rm -r*"}
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	if r := lastResult(a); len(*ins) != 0 || r.Text != "denied by policy" {
		t.Fatalf("ran %v, result %+v", *ins, r)
	}
}

func TestPostToolBlockAppends(t *testing.T) {
	block := func(_ context.Context, p hook.Payload) hook.Result {
		if p.Output == nil || *p.Output != "exit 0\nout" || p.Tool != "shell" {
			return hook.Result{}
		}
		return hook.Result{Block: true, Reason: "check failed"}
	}
	p := &fakeProvider{resps: []model.Response{shellCall("t1", "ls"), text("ok")}}
	a, _, _ := hooked(t, p, on{hook.PostTool, block}, "exit 0\nout")
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	if r := lastResult(a); !strings.HasSuffix(r.Text, "\n[hook] check failed") {
		t.Fatalf("result %q", r.Text)
	}
}

func TestPreStepBlockEndsTurn(t *testing.T) {
	block := func(context.Context, hook.Payload) hook.Result { return hook.Result{Block: true, Reason: "frozen"} }
	p := &fakeProvider{}
	a, _, _ := hooked(t, p, on{hook.PreStep, block})
	_, err := a.Turn(context.Background(), "q")
	last := a.History[len(a.History)-1]
	if !errors.Is(err, ErrBlocked) || !strings.Contains(err.Error(), "frozen") || len(p.reqs) != 0 {
		t.Fatalf("err %v, %d requests", err, len(p.reqs))
	}
	if last.Role != model.RoleAssistant || !strings.HasPrefix(textOf(last), "[no reply:") {
		t.Fatalf("history ends with %+v", last)
	}
}

func TestPreRequestPayload(t *testing.T) {
	var got hook.Payload
	seen := func(_ context.Context, p hook.Payload) hook.Result { got = p; return hook.Result{} }
	a, _, _ := hooked(t, &fakeProvider{resps: []model.Response{text("ok")}}, on{hook.PreRequest, seen})
	a.SessionID, a.Cwd = "s1", "/r"
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	if got.Event != "pre-request" || got.Session != "s1" || got.Cwd != "/r" || got.Step != 1 ||
		got.Model != "claude-opus-5-5" || got.Messages != 1 || got.PrefixHash == "" {
		t.Fatalf("payload %+v", got)
	}
}

func TestTurnEndBlockCapped(t *testing.T) {
	block := func(context.Context, hook.Payload) hook.Result { return hook.Result{Block: true, Reason: "keep going"} }
	p := &fakeProvider{resps: []model.Response{text("a"), text("b"), text("c"), text("d")}}
	a, path, _ := hooked(t, p, on{hook.TurnEnd, block})
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	nudges := 0
	for _, m := range a.History {
		if m.Role == model.RoleUser && textOf(m) == "[turn-end hook] keep going" {
			nudges++
		}
	}
	if len(p.reqs) != 4 || nudges != 3 || a.History[len(a.History)-1].Role != model.RoleAssistant {
		t.Fatalf("%d requests, %d nudges", len(p.reqs), nudges)
	}
	evs, err := session.Read(path)
	if err != nil || !reflect.DeepEqual(session.Derive(evs), a.History) {
		t.Fatalf("log does not derive history: %v", err)
	}
}

func TestTurnEndPayload(t *testing.T) {
	var got hook.Payload
	seen := func(_ context.Context, p hook.Payload) hook.Result { got = p; return hook.Result{} }
	p := &fakeProvider{resps: []model.Response{shellCall("t1", "go test ./..."), text("ok")}}
	a, _, _ := hooked(t, p, on{hook.TurnEnd, seen}, "exit 0\nok")
	a.Cfg.Test = []string{"go test*"}
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	if got.Status != "done" || got.Steps != 2 || got.Test != "pass" || got.Usage == nil {
		t.Fatalf("payload %+v", got)
	}
}

func TestTestStatus(t *testing.T) {
	tests := []struct {
		name string
		cmds []string
		outs []string
		want model.TestStatus
	}{
		{"pass", []string{"go test ./..."}, []string{"exit 0\nok"}, model.TestPass},
		{"fail", []string{"go test ./..."}, []string{"exit 1\nFAIL"}, model.TestFail},
		{"not a test", []string{"go build ./..."}, []string{"exit 1\n"}, model.TestNone},
		{"last wins", []string{"go test ./a", "go test ./a"}, []string{"exit 1\n", "exit 0\n"}, model.TestPass},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var resps []model.Response
			for i, c := range tt.cmds {
				resps = append(resps, shellCall("t"+string(rune('0'+i)), c))
			}
			a, path, _ := hooked(t, &fakeProvider{resps: append(resps, text("ok"))}, on{}, tt.outs...)
			a.Cfg.Test = []string{"go test*"}
			res, err := a.Turn(context.Background(), "q")
			if err != nil || res.Test != tt.want {
				t.Fatalf("test %v, err %v", res.Test, err)
			}
			evs, _ := session.Read(path)
			if end := evs[len(evs)-1]; end.Kind != session.KindTurnEnd || end.Turn.Test != tt.want {
				t.Fatalf("logged turn end %+v", end.Turn)
			}
		})
	}
}
