package tui

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeBackend runs turn for every Turn and Compact.
type fakeBackend struct {
	turn   func(ctx context.Context, text string, emit func(AgentEvent)) TurnEnd
	shell  func(ctx context.Context, cmd string, emit func(AgentEvent)) TurnEnd
	undo   func(ctx context.Context, force bool, emit func(AgentEvent)) TurnEnd
	mu     sync.Mutex
	resets int
	mode   model.PermMode
}

func (b *fakeBackend) Turn(ctx context.Context, text string, m model.PermMode, emit func(AgentEvent)) TurnEnd {
	b.mu.Lock()
	b.mode = m
	b.mu.Unlock()
	return b.turn(ctx, text, emit)
}

func (b *fakeBackend) Compact(ctx context.Context, emit func(AgentEvent)) TurnEnd {
	return b.turn(ctx, "/compact", emit)
}

func (b *fakeBackend) Shell(ctx context.Context, cmd string, emit func(AgentEvent)) TurnEnd {
	return b.shell(ctx, cmd, emit)
}

func (b *fakeBackend) Undo(ctx context.Context, force bool, emit func(AgentEvent)) TurnEnd {
	if b.undo == nil {
		return TurnEnd{}
	}
	return b.undo(ctx, force, emit)
}

func (b *fakeBackend) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.resets++
}

// runAsync runs the UI on c with b until it quits.
func runAsync(c *fakeConsole, b Backend) <-chan error {
	done := make(chan error, 1)
	go func() {
		done <- run(context.Background(), c, Options{Getenv: noEnv, Backend: b, settle: time.Millisecond}, time.Now)
	}()
	return done
}

func waitOut(t *testing.T, c *fakeConsole, sub string) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if strings.Contains(c.output(), sub) {
			return
		}
	}
	t.Fatalf("no %q in the output", sub)
}

func quitRun(t *testing.T, c *fakeConsole, done <-chan error) {
	t.Helper()
	c.send(ctrlCEv, ctrlCEv)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("run did not quit")
	}
}

func say(c *fakeConsole, text string) {
	c.send(typeEvents(text)...)
	c.send(key(KeyEnter, 0))
}

func TestRunTurnStreams(t *testing.T) {
	b := &fakeBackend{turn: func(_ context.Context, text string, emit func(AgentEvent)) TurnEnd {
		emit(AgentEvent{Kind: AgentText, Text: "Hel"})
		emit(AgentEvent{Kind: AgentText, Text: "lo " + text})
		emit(AgentEvent{Kind: AgentTool, Tool: "read", Input: json.RawMessage(`{"path":"a.go"}`)})
		return TurnEnd{Status: Status{Tokens: 1234}}
	}}
	c := newFake()
	done := runAsync(c, b)
	say(c, "hi")
	waitOut(t, c, "1.2k")
	c.send(Event{Key: KeyResize, W: 80, H: 24}) // a full repaint, so whole rows are in the output
	waitOut(t, c, "Hello hi")
	waitOut(t, c, " a.go") // name and argument are styled apart
	quitRun(t, c, done)
	if b.mode != model.PermAsk {
		t.Fatal("the turn runs in the mode it was sent in", b.mode)
	}
}

// askTurn asks once and reports the answer, and whether its ctx ended, on got.
func askTurn(got chan<- [2]bool) func(context.Context, string, func(AgentEvent)) TurnEnd {
	return func(ctx context.Context, _ string, emit func(AgentEvent)) TurnEnd {
		reply := make(chan model.Approval, 1)
		emit(AgentEvent{Kind: AgentAsk, Tool: "shell", Input: json.RawMessage(`{"command":"ls"}`), Reply: reply})
		var allow, cancelled bool
		select {
		case a := <-reply:
			allow = a.Allow
		case <-ctx.Done():
		}
		select {
		case <-ctx.Done():
			cancelled = true
		case <-time.After(100 * time.Millisecond):
		}
		got <- [2]bool{allow, cancelled}
		if cancelled {
			return TurnEnd{Note: "[cancelled]"}
		}
		return TurnEnd{Note: "ran"}
	}
}

func TestRunAskReply(t *testing.T) {
	got := make(chan [2]bool, 1)
	c := newFake()
	done := runAsync(c, &fakeBackend{turn: askTurn(got)})
	say(c, "hi")
	waitOut(t, c, "1 Allow once")
	time.Sleep(askGrace) // keys sooner were typed for the next message
	c.send(Event{Key: KeyRune, Rune: '1'})
	if r := <-got; !r[0] || r[1] {
		t.Fatal("allowed, not cancelled:", r)
	}
	waitOut(t, c, "ran")
	quitRun(t, c, done)
}

func TestRunCancelDuringAsk(t *testing.T) {
	got := make(chan [2]bool, 1)
	c := newFake()
	done := runAsync(c, &fakeBackend{turn: askTurn(got)})
	say(c, "hi")
	waitOut(t, c, "1 Allow once")
	c.send(ctrlCEv)
	if r := <-got; r[0] || !r[1] {
		t.Fatal("denied and cancelled:", r)
	}
	waitOut(t, c, "[cancelled]")
	quitRun(t, c, done)
}

func TestRunCoalescesText(t *testing.T) {
	b := &fakeBackend{turn: func(_ context.Context, _ string, emit func(AgentEvent)) TurnEnd {
		for range 2000 {
			emit(AgentEvent{Kind: AgentText, Text: "x"})
		}
		return TurnEnd{Status: Status{Tokens: 7777}}
	}}
	c := newFake()
	done := runAsync(c, b)
	say(c, "hi")
	waitOut(t, c, "7.8k")
	quitRun(t, c, done)
	if n := strings.Count(c.output(), "\x1b[?2026h"); n >= 200 {
		t.Fatalf("%d paints for 2000 chunks", n)
	}
}

func TestRunQuitWhileBusy(t *testing.T) {
	started, ended := make(chan struct{}), make(chan struct{})
	b := &fakeBackend{turn: func(ctx context.Context, _ string, _ func(AgentEvent)) TurnEnd {
		close(started)
		<-ctx.Done()
		time.Sleep(50 * time.Millisecond) // the UI waits for the turn to wind down
		close(ended)
		return TurnEnd{Note: "[cancelled]"}
	}}
	c := newFake()
	done := runAsync(c, b)
	say(c, "hi")
	<-started
	say(c, "/exit")
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("run did not quit")
	}
	select {
	case <-ended:
	default:
		t.Fatal("run returned before the turn ended")
	}
}

func TestRunResetOnNew(t *testing.T) {
	b := &fakeBackend{turn: func(context.Context, string, func(AgentEvent)) TurnEnd { return TurnEnd{} }}
	c := newFake()
	done := runAsync(c, b)
	say(c, "/new")
	waitOut(t, c, "Ask anything")
	quitRun(t, c, done)
	if b.resets != 1 {
		t.Fatal(b.resets)
	}
}
