package main

import (
	"clicoder/internal/model"
	"clicoder/internal/tui"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBackendAttach(t *testing.T) {
	b, root := newBackend(t, &fakeProvider{resps: []model.Response{answer("ok")}})
	if err := os.WriteFile(filepath.Join(root, "n.txt"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var e events
	b.Turn(context.Background(), "read @n.txt", model.PermAsk, e.emit)
	if got := userTexts(t, root); len(got) != 1 || got[0] != "read @n.txt\n\n<file path=\"n.txt\">\n1\thi\n</file>" {
		t.Fatalf("%q", got)
	}
}

func shellRun(t *testing.T, b *tuiBackend, ctx context.Context, cmd string) (events, tui.TurnEnd) {
	t.Helper()
	var e events
	end := b.Shell(ctx, cmd, e.emit)
	return e, end
}

func TestBackendShell(t *testing.T) {
	b, _ := newBackend(t, &fakeProvider{})
	e, end := shellRun(t, b, context.Background(), "echo hi")
	if len(e.got) != 2 || e.got[0].Kind != tui.AgentTool || e.got[0].Tool != "shell" ||
		string(e.got[0].Input) != `{"command":"echo hi"}` || e.got[0].ID != e.got[1].ID {
		t.Fatalf("%+v", e.got)
	}
	if ev := e.got[1]; ev.Kind != tui.AgentToolEnd || ev.Err || !strings.Contains(ev.Text, "hi") || end.Err {
		t.Fatalf("%+v %+v", ev, end)
	}
	if b.a != nil {
		t.Fatal("! opens no session")
	}
}

func TestBackendShellDeny(t *testing.T) {
	b, root := newBackend(t, &fakeProvider{resps: []model.Response{answer("ok")}})
	e, _ := shellRun(t, b, context.Background(), "rm -r x")
	if len(e.got) != 2 || !e.got[1].Err || e.got[1].Text != "denied by the deny list" {
		t.Fatalf("%+v", e.got)
	}
	b.Turn(context.Background(), "q", model.PermAsk, e.emit)
	if got := userTexts(t, root); len(got) != 1 || got[0] != "q" {
		t.Fatalf("%q", got)
	}
}

func TestBackendShellPrefix(t *testing.T) {
	b, root := newBackend(t, &fakeProvider{resps: []model.Response{answer("ok"), answer("ok")}})
	e, _ := shellRun(t, b, context.Background(), "echo hi")
	b.Turn(context.Background(), "q", model.PermAsk, e.emit)
	b.Turn(context.Background(), "q2", model.PermAsk, e.emit)
	got := userTexts(t, root)
	if len(got) != 2 || !strings.HasPrefix(got[0], "The user ran: echo hi\nexit 0\nhi") ||
		!strings.HasSuffix(got[0], "\n\nq") || got[1] != "q2" {
		t.Fatalf("%q", got)
	}
}

func TestBackendShellCancel(t *testing.T) {
	b, root := newBackend(t, &fakeProvider{resps: []model.Response{answer("ok")}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	e, end := shellRun(t, b, ctx, "echo hi")
	if end.Note != "[cancelled]" {
		t.Fatalf("%+v", end)
	}
	b.Turn(context.Background(), "q", model.PermAsk, e.emit)
	if got := userTexts(t, root); len(got) != 1 || got[0] != "q" {
		t.Fatalf("%q", got)
	}
}

func TestBackendResetDropsRan(t *testing.T) {
	b, root := newBackend(t, &fakeProvider{resps: []model.Response{answer("ok")}})
	e, _ := shellRun(t, b, context.Background(), "echo hi")
	b.Reset()
	b.Turn(context.Background(), "q", model.PermAsk, e.emit)
	if got := userTexts(t, root); len(got) != 1 || got[0] != "q" {
		t.Fatalf("%q", got)
	}
}

// A long "!" output is cut like a tool result before it reaches the UI and the model.
func TestBackendShellCut(t *testing.T) {
	b, _ := newBackend(t, &fakeProvider{})
	cmd := "seq 5000"
	if runtime.GOOS == "windows" {
		cmd = "1..5000"
	}
	e, _ := shellRun(t, b, context.Background(), cmd)
	if len(e.got) != 2 || len(e.got[1].Text) > 20<<10 || len(b.ran) != 1 || len(b.ran[0]) > 20<<10 {
		t.Fatalf("ui %d bytes, model %d bytes", len(e.got[1].Text), len(strings.Join(b.ran, "")))
	}
}

func TestBackendAttachWarns(t *testing.T) {
	b, _ := newBackend(t, &fakeProvider{resps: []model.Response{answer("ok")}})
	var e events
	b.Turn(context.Background(), "read @nope.txt", model.PermAsk, e.emit)
	if len(e.got) == 0 || e.got[0].Kind != tui.AgentWarn || e.got[0].Text != "not attached: @nope.txt" {
		t.Fatalf("%+v", e.got)
	}
}
