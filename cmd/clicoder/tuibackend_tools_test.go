package main

import (
	"clicoder/internal/model"
	"clicoder/internal/session"
	"clicoder/internal/tui"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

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

func TestBackendAlwaysShell(t *testing.T) {
	shell := func(id, cmd string) model.Response {
		in, _ := json.Marshal(map[string]string{"command": cmd})
		return model.Response{
			Stop: model.StopToolUse, Usage: model.Usage{Input: 10, Output: 2},
			Message: model.Message{Role: model.RoleAssistant, Blocks: []model.Block{{
				Kind: model.BlockToolUse, ToolID: id, ToolName: "shell", Input: in,
			}}},
		}
	}
	p := &fakeProvider{resps: []model.Response{shell("t1", "echo hi x"), shell("t2", "echo hi y"), answer("done")}}
	b, _ := newBackend(t, p)
	e := events{always: true}
	b.Turn(context.Background(), "go", model.PermAsk, e.emit)
	var asks []string
	for _, ev := range e.got {
		if ev.Kind == tui.AgentAsk {
			asks = append(asks, ev.Pattern)
		}
	}
	if len(asks) != 1 || asks[0] != "echo hi *" {
		t.Fatal(asks)
	}
}

func TestBackendKeepsFileBefore(t *testing.T) {
	call := model.Response{
		Stop: model.StopToolUse, Usage: model.Usage{Input: 10, Output: 2},
		Message: model.Message{Role: model.RoleAssistant, Blocks: []model.Block{{
			Kind: model.BlockToolUse, ToolID: "t1", ToolName: "write",
			Input: json.RawMessage(`{"path":"f.txt","content":"new"}`),
		}}},
	}
	b, root := newBackend(t, &fakeProvider{resps: []model.Response{call, answer("done")}})
	if err := os.WriteFile(filepath.Join(root, "f.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	var e events
	b.Turn(context.Background(), "go", model.PermAutoEdit, e.emit)
	evs, err := session.Read(onlySession(t, root))
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range evs {
		if ev.Kind == session.KindFileBefore && string(ev.File.Content) == "old" && ev.File.Existed {
			return
		}
	}
	t.Fatal("no file-before event")
}
