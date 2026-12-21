package main

import (
	"clicoder/internal/agent"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"clicoder/internal/tui"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// events records what a backend call emitted, answering every ask with allow.
type events struct {
	got   []tui.AgentEvent
	allow bool
}

func (e *events) emit(ev tui.AgentEvent) {
	e.got = append(e.got, ev)
	if ev.Kind == tui.AgentAsk {
		ev.Reply <- e.allow
	}
}

func (e *events) text() string {
	var b strings.Builder
	for _, ev := range e.got {
		if ev.Kind == tui.AgentText {
			b.WriteString(ev.Text)
		}
	}
	return b.String()
}

func sessionFiles(t *testing.T, root string) []string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(root, ".clicoder", "sessions", "*.jsonl"))
	return files
}

func newBackend(t *testing.T, p *fakeProvider) (*tuiBackend, string) {
	t.Helper()
	cfg := testConfig(t)
	b := &tuiBackend{cfg: cfg, p: p}
	t.Cleanup(func() { _ = b.close() })
	return b, cfg.Root
}

func TestBackendNoSessionUntilTurn(t *testing.T) {
	b, root := newBackend(t, &fakeProvider{resps: []model.Response{answer("hi")}})
	b.Reset()
	if files := sessionFiles(t, root); len(files) != 0 {
		t.Fatal(files)
	}
}

func TestBackendTurn(t *testing.T) {
	b, root := newBackend(t, &fakeProvider{resps: []model.Response{answer("hello")}})
	var e events
	end := b.Turn(context.Background(), "hi", model.PermAsk, e.emit)
	if e.text() != "hello" || end.Status.Tokens != 12 || end.Note != "" || end.Err || !end.Status.HasCost {
		t.Fatalf("%q %+v", e.text(), end)
	}
	if end.Status.Cache != 0 || end.Status.Cost <= 0 {
		t.Fatalf("%+v", end.Status)
	}
	if files := sessionFiles(t, root); len(files) != 1 {
		t.Fatal(files)
	}
}

// userTexts are the logged user messages' texts.
func userTexts(t *testing.T, root string) []string {
	t.Helper()
	evs, err := session.Read(onlySession(t, root))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range session.Derive(evs) {
		if m.Role == model.RoleUser && m.Blocks[0].Kind == model.BlockText {
			out = append(out, m.Blocks[0].Text)
		}
	}
	return out
}

func TestBackendPlanNote(t *testing.T) {
	b, root := newBackend(t, &fakeProvider{resps: []model.Response{answer("ok")}})
	var e events
	for _, m := range []model.PermMode{model.PermAsk, model.PermPlan, model.PermAsk} {
		b.Turn(context.Background(), "q", m, e.emit)
	}
	got := userTexts(t, root)
	if len(got) != 3 || got[0] != "q" || !strings.HasPrefix(got[1], "[Plan mode: read-only.") ||
		!strings.HasPrefix(got[2], "[Build mode:") || !strings.HasSuffix(got[2], "\nq") {
		t.Fatalf("%q", got)
	}
}

func TestBackendAsk(t *testing.T) {
	call := model.Response{
		Stop: model.StopToolUse, Usage: model.Usage{Input: 10, Output: 2},
		Message: model.Message{Role: model.RoleAssistant, Blocks: []model.Block{{
			Kind: model.BlockToolUse, ToolID: "t1", ToolName: "shell", Input: json.RawMessage(`{"command":"touch x"}`),
		}}},
	}
	p := &fakeProvider{resps: []model.Response{call, answer("done")}}
	b, _ := newBackend(t, p)
	var e events
	b.Turn(context.Background(), "go", model.PermAsk, e.emit)
	var asked bool
	for _, ev := range e.got {
		asked = asked || ev.Kind == tui.AgentAsk && ev.Tool == "shell" && cap(ev.Reply) == 1
	}
	last := p.reqs[1].Messages[len(p.reqs[1].Messages)-1].Blocks[0]
	if !asked || !strings.Contains(last.Text, "denied by user") {
		t.Fatalf("asked %v, result %+v", asked, last)
	}
}

func TestBackendAskCancelled(t *testing.T) {
	b, _ := newBackend(t, &fakeProvider{})
	ctx, cancel := context.WithCancel(context.Background())
	b.emit = func(tui.AgentEvent) { cancel() } // never answers
	if ok, err := b.Approve(ctx, "shell", nil); ok.Allow || err != nil {
		t.Fatal(ok, err)
	}
}

func TestBackendReset(t *testing.T) {
	b, root := newBackend(t, &fakeProvider{resps: []model.Response{answer("ok")}})
	var e events
	b.Turn(context.Background(), "a", model.PermAsk, e.emit)
	b.Reset()
	end := b.Turn(context.Background(), "b", model.PermPlan, e.emit)
	if files := sessionFiles(t, root); len(files) != 2 || end.Status.Tokens != 12 {
		t.Fatal(files, end.Status)
	}
}

func TestBackendCompact(t *testing.T) {
	b, root := newBackend(t, &fakeProvider{resps: []model.Response{answer("ok"), answer("summary")}})
	var e events
	end := b.Compact(context.Background(), e.emit)
	if end.Note != "nothing to compact" || len(sessionFiles(t, root)) != 0 {
		t.Fatalf("%+v", end)
	}
	b.Turn(context.Background(), "a", model.PermAsk, e.emit)
	if end := b.Compact(context.Background(), e.emit); end.Note != "conversation compacted" || end.Status.Tokens != 24 {
		t.Fatalf("%+v", end)
	}
}

func TestEndNote(t *testing.T) {
	cases := []struct {
		res  agent.TurnResult
		err  error
		note string
		bad  bool
	}{
		{agent.TurnResult{}, context.Canceled, "[cancelled]", false},
		{agent.TurnResult{}, errBadSessionID, "error: " + errBadSessionID.Error(), true},
		{agent.TurnResult{Stop: model.StopMaxTokens}, nil, "[stopped: max_tokens]", false},
		{agent.TurnResult{Stop: model.StopRefusal, Text: "no"}, nil, "no", false},
		{agent.TurnResult{}, nil, "", false},
	}
	for _, c := range cases {
		if note, bad := endNote(c.res, c.err); note != c.note || bad != c.bad {
			t.Errorf("%+v %v: %q %v", c.res, c.err, note, bad)
		}
	}
}

// --yes lets the UI reach bypass mode; it must not stop ask mode from asking.
func TestBackendYesStillAsksInAskMode(t *testing.T) {
	call := model.Response{
		Stop: model.StopToolUse,
		Message: model.Message{Role: model.RoleAssistant, Blocks: []model.Block{{
			Kind: model.BlockToolUse, ToolID: "t1", ToolName: "shell", Input: json.RawMessage(`{"command":"touch x"}`),
		}}},
	}
	b, _ := newBackend(t, &fakeProvider{resps: []model.Response{call, answer("done")}})
	b.cfg.Yes = true
	var e events
	b.Turn(context.Background(), "go", model.PermAsk, e.emit)
	for _, ev := range e.got {
		if ev.Kind == tui.AgentAsk {
			return
		}
	}
	t.Fatal("ask mode ran a shell command without asking")
}

func TestBackendToolEvents(t *testing.T) {
	call := model.Response{
		Stop: model.StopToolUse, Usage: model.Usage{Input: 10, Output: 2},
		Message: model.Message{Role: model.RoleAssistant, Blocks: []model.Block{{
			Kind: model.BlockToolUse, ToolID: "t1", ToolName: "edit",
			Input: json.RawMessage(`{"path":"f.txt","old":"b","new":"c"}`),
		}}},
	}
	b, root := newBackend(t, &fakeProvider{resps: []model.Response{call, answer("done")}})
	if err := os.WriteFile(filepath.Join(root, "f.txt"), []byte("a\nb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var e events
	b.Turn(context.Background(), "go", model.PermAutoEdit, e.emit)
	var tool, end *tui.AgentEvent
	for i, ev := range e.got {
		switch ev.Kind {
		case tui.AgentTool:
			tool = &e.got[i]
		case tui.AgentToolEnd:
			end = &e.got[i]
		}
	}
	if tool == nil || tool.ID != "t1" || !tool.Preview || tool.Before != "a\nb\n" || tool.After != "a\nc\n" {
		t.Fatalf("tool %+v", tool)
	}
	if end == nil || end.ID != "t1" || end.Err || end.Text != "edited f.txt" {
		t.Fatalf("end %+v", end)
	}
}
