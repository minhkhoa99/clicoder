package tui

import (
	"context"
	"testing"
)

func withInput(s State, text string) State {
	s.Input = setInput(s.Input, text)
	return s
}

func TestBangSubmit(t *testing.T) {
	s, ef := press(withInput(stAI(), "!go test ./..."), KeyEnter, 0)
	if ef.Shell != "go test ./..." || ef.Turn != "" || ef.Submit != "!go test ./..." || !s.Busy {
		t.Fatalf("%+v busy=%v", ef, s.Busy)
	}
	if len(s.Log) != 0 || s.Input.Text() != "" || s.Input.Hist[len(s.Input.Hist)-1] != "!go test ./..." {
		t.Fatalf("%+v %+v", s.Log, s.Input)
	}
}

func TestBangBusy(t *testing.T) {
	s, ef := press(withInput(stBusy(), "!ls"), KeyEnter, 0)
	if ef.Shell != "" || s.Notice != busyNotice || s.Input.Text() != "!ls" {
		t.Fatalf("%+v %q", ef, s.Notice)
	}
}

func TestBangEmpty(t *testing.T) {
	s, ef := press(withInput(stAI(), "!  "), KeyEnter, 0)
	if ef.Shell != "" || s.Busy || s.Notice != "type a command after !" || s.Input.Text() != "!  " {
		t.Fatalf("%+v %q", ef, s.Notice)
	}
}

func TestBangNoBackend(t *testing.T) {
	s, ef := press(withInput(st(), "!ls"), KeyEnter, 0)
	if ef.Shell != "" || s.Busy || len(s.Log) != 1 || s.Log[0].Kind != EntryErr ||
		s.Log[0].Text != "! needs the AI backend" || s.Input.Text() != "" {
		t.Fatalf("%+v %+v", ef, s.Log)
	}
}

func TestBangRuns(t *testing.T) {
	c := newFake()
	b := &fakeBackend{shell: func(_ context.Context, cmd string, emit func(AgentEvent)) TurnEnd {
		emit(toolEv("u1", "shell", `{"command":"`+cmd+`"}`))
		emit(endEv("u1", "exit 0\nhi", false))
		return TurnEnd{}
	}}
	done := runAsync(c, b)
	say(c, "!echo hi")
	waitOut(t, c, "✓")
	c.send(Event{Key: KeyResize, W: 80, H: 24}) // a full repaint, so whole rows are in the output
	waitOut(t, c, "Bash")
	waitOut(t, c, " echo hi")
	quitRun(t, c, done)
}
