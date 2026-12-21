package main

import (
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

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

// The dialog shows the change of the input it asks about, after pre-tool hooks: Approve carries its preview.
func TestApproveCarriesPreview(t *testing.T) {
	b, root := newBackend(t, &fakeProvider{})
	setF(t, root, "old\n")
	var e events
	b.emit = e.emit
	in := json.RawMessage(`{"path":"f.txt","content":"new\n"}`)
	if _, err := b.Approve(context.Background(), "write", in); err != nil {
		t.Fatal(err)
	}
	if ev := e.got[0]; !ev.Preview || ev.Before != "old\n" || ev.After != "new\n" {
		t.Fatalf("%+v", ev)
	}
}
