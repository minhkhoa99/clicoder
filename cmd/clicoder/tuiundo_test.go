package main

import (
	"clicoder/internal/model"
	"clicoder/internal/session"
	"clicoder/internal/tui"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func callTool(name, in string) model.Response {
	return model.Response{
		Stop: model.StopToolUse, Usage: model.Usage{Input: 10, Output: 2},
		Message: model.Message{Role: model.RoleAssistant, Blocks: []model.Block{{
			Kind: model.BlockToolUse, ToolID: "t" + name, ToolName: name, Input: json.RawMessage(in),
		}}},
	}
}

func writeCall(content string) model.Response {
	return callTool("write", `{"path":"f.txt","content":"`+content+`"}`)
}

func readF(t *testing.T, root string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, "f.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func setF(t *testing.T, root, s string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "f.txt"), []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func undone(e events) (string, bool) {
	for _, ev := range e.got {
		if ev.Kind == tui.AgentUndone {
			return ev.Text, true
		}
	}
	return "", false
}

func asked(e events) []string {
	for _, ev := range e.got {
		if ev.Kind == tui.AgentUndoAsk {
			return ev.List
		}
	}
	return nil
}

func TestUndoRestores(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{writeCall("new"), answer("done"), answer("ok")}}
	b, root := newBackend(t, p)
	setF(t, root, "old")
	var e events
	b.Turn(context.Background(), "go", model.PermAutoEdit, e.emit)
	if readF(t, root) != "new" {
		t.Fatal("the turn wrote f.txt")
	}
	var u events
	end := b.Undo(context.Background(), false, u.emit)
	if text, ok := undone(u); !ok || text != "go" || readF(t, root) != "old" || end.Err {
		t.Fatalf("%+v %+v", u.got, end)
	}
	if len(b.a.History) != 0 {
		t.Fatal(b.a.History)
	}
	b.Turn(context.Background(), "again", model.PermAutoEdit, e.emit)
	last := p.reqs[len(p.reqs)-1].Messages
	if len(last) == 0 || last[0].Blocks[0].Text != "again" {
		t.Fatalf("%+v", last)
	}
}

func TestUndoTwice(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{writeCall("v1"), answer("a"), writeCall("v2"), answer("b")}}
	b, root := newBackend(t, p)
	setF(t, root, "v0")
	var e events
	b.Turn(context.Background(), "one", model.PermAutoEdit, e.emit)
	b.Turn(context.Background(), "two", model.PermAutoEdit, e.emit)
	var u events
	b.Undo(context.Background(), false, u.emit)
	if readF(t, root) != "v1" {
		t.Fatal(readF(t, root))
	}
	b.Undo(context.Background(), false, u.emit)
	if readF(t, root) != "v0" || asked(u) != nil {
		t.Fatal(readF(t, root), asked(u))
	}
}

func TestUndoAsksWhenChanged(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{writeCall("new"), answer("done")}}
	b, root := newBackend(t, p)
	setF(t, root, "old")
	var e events
	b.Turn(context.Background(), "go", model.PermAutoEdit, e.emit)
	setF(t, root, "user")
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(root, "f.txt"), later, later); err != nil {
		t.Fatal(err)
	}
	var u events
	b.Undo(context.Background(), false, u.emit)
	if got := asked(u); !slices.Contains(got, "changed since: f.txt") || readF(t, root) != "user" {
		t.Fatal(got, readF(t, root))
	}
	if _, ok := undone(u); ok {
		t.Fatal("not undone before the user agrees")
	}
	b.Undo(context.Background(), true, u.emit)
	if readF(t, root) != "old" {
		t.Fatal(readF(t, root))
	}
}

func TestUndoShellWarns(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{callTool("shell", `{"command":"echo hi"}`), answer("done")}}
	b, _ := newBackend(t, p)
	var e events
	b.Turn(context.Background(), "go", model.PermBypass, e.emit)
	var u events
	b.Undo(context.Background(), false, u.emit)
	if got := asked(u); !slices.Contains(got, "shell commands of this turn are not undone") {
		t.Fatal(got)
	}
}

func TestUndoNothing(t *testing.T) {
	b, _ := newBackend(t, &fakeProvider{resps: []model.Response{answer("a"), answer("summary")}})
	var u events
	if end := b.Undo(context.Background(), false, u.emit); end.Note != "nothing to undo" || end.Err {
		t.Fatalf("%+v", end)
	}
	b.Turn(context.Background(), "q", model.PermAsk, u.emit)
	b.Compact(context.Background(), u.emit)
	if end := b.Undo(context.Background(), false, u.emit); end.Note != "cannot undo past a compaction" {
		t.Fatalf("%+v", end)
	}
}

func TestUndoModeNote(t *testing.T) {
	b, root := newBackend(t, &fakeProvider{resps: []model.Response{answer("ok")}})
	var e events
	b.Turn(context.Background(), "q1", model.PermAsk, e.emit)
	b.Turn(context.Background(), "q2", model.PermPlan, e.emit)
	b.Undo(context.Background(), false, e.emit)
	b.Turn(context.Background(), "q3", model.PermPlan, e.emit)
	evs, err := session.Read(onlySession(t, root))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range session.Derive(evs) {
		if m.Role == model.RoleUser {
			got = append(got, m.Blocks[0].Text)
		}
	}
	if len(got) != 2 || got[0] != "q1" || !strings.HasPrefix(got[1], "[Plan mode") {
		t.Fatalf("%q", got)
	}
}

// Two spellings of one path (Windows ignores case): the earliest state must win.
func TestRestoreAllEarliestWins(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("case-insensitive paths")
	}
	root := t.TempDir()
	p := filepath.Join(root, "f.txt")
	u := session.Undo{Files: []session.UndoFile{
		{Before: model.FileBefore{Path: p, Content: []byte("v0"), Existed: true}},
		{Before: model.FileBefore{Path: strings.ToUpper(p), Content: []byte("v1"), Existed: true}},
	}}
	if _, err := restoreAll(root, u); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "v0" {
		t.Fatal(string(b))
	}
}

func TestUndoResetsUsed(t *testing.T) {
	big := answer("big")
	big.Usage = model.Usage{Input: 150000, Output: 2}
	p := &fakeProvider{resps: []model.Response{answer("ok"), big}}
	b, _ := newBackend(t, p)
	var e events
	b.Turn(context.Background(), "q1", model.PermAsk, e.emit)
	used := b.a.Used
	b.Turn(context.Background(), "q2", model.PermAsk, e.emit)
	b.Undo(context.Background(), false, e.emit)
	if b.a.Used != used {
		t.Fatal(b.a.Used, used)
	}
}

// "!" output sent with the undone turn goes with the next message again.
func TestUndoKeepsRan(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{answer("ok"), answer("ok2")}}
	b, _ := newBackend(t, p)
	shellRun(t, b, context.Background(), "echo hi")
	var e events
	b.Turn(context.Background(), "go", model.PermAsk, e.emit)
	b.Undo(context.Background(), false, e.emit)
	b.Turn(context.Background(), "again", model.PermAsk, e.emit)
	if got := p.reqs[len(p.reqs)-1].Messages[0].Blocks[0].Text; !strings.Contains(got, "The user ran: echo hi") {
		t.Fatalf("%q", got)
	}
}

// A turn that ends before its message is logged says so: /undo then skips it in the transcript.
func TestTurnLost(t *testing.T) {
	b, _ := newBackend(t, &fakeProvider{resps: []model.Response{answer("ok")}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var e events
	if end := b.Turn(ctx, "q", model.PermAsk, e.emit); !end.Lost {
		t.Fatalf("%+v", end)
	}
	if end := b.Turn(context.Background(), "q", model.PermAsk, e.emit); end.Lost {
		t.Fatalf("%+v", end)
	}
}
