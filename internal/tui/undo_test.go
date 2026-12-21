package tui

import (
	"context"
	"strings"
	"testing"
)

func TestUndoCommand(t *testing.T) {
	s, ef := press(withInput(stAI(), "/undo"), KeyEnter, 0)
	if !ef.Undo || ef.Force || !s.Busy {
		t.Fatalf("%+v busy=%v", ef, s.Busy)
	}
	s, ef = press(withInput(stBusy(), "/undo"), KeyEnter, 0)
	if ef.Undo || s.Notice != busyNotice {
		t.Fatalf("%+v %q", ef, s.Notice)
	}
	s, ef = press(withInput(st(), "/undo"), KeyEnter, 0)
	if ef.Undo || s.Notice == "" {
		t.Fatalf("%+v %q", ef, s.Notice)
	}
}

func TestUndoConfirm(t *testing.T) {
	s := chatSt([]Entry{{Kind: EntryUser, Text: "hi"}})
	s = OnAgent(s, AgentEvent{Kind: AgentUndoAsk, List: []string{"changed since: f.txt"}}, t0)
	s = OnAgent(s, AgentEvent{Kind: AgentEnd}, t0)
	if len(s.Confirm) != 1 {
		t.Fatal("the warnings wait for an answer")
	}
	out := View(s, t0).String()
	if !strings.Contains(out, "changed since: f.txt") || !strings.Contains(out, "enter undo anyway · esc cancel") {
		t.Fatal(out)
	}
	s2, ef := press(s, KeyEnter, 0)
	if !ef.Undo || !ef.Force || s2.Confirm != nil || !s2.Busy {
		t.Fatalf("%+v", ef)
	}
	s2, ef = press(s, KeyEsc, 0)
	if ef != (Effect{}) || s2.Confirm != nil || s2.Busy {
		t.Fatalf("%+v", ef)
	}
}

func TestUndone(t *testing.T) {
	s := chatSt([]Entry{
		{Kind: EntryUser, Text: "one"},
		{Kind: EntryAI, Text: "a"},
		{Kind: EntryUser, Text: "fix it"},
		{Kind: EntryAI, Text: "b"},
	})
	s.Busy = true
	s = OnAgent(s, AgentEvent{Kind: AgentUndone, Text: "fix it"}, t0)
	if s.Input.Text() != "fix it" || len(s.Log) != 2 || s.Log[1].Text != "a" {
		t.Fatalf("%q %+v", s.Input.Text(), s.Log)
	}
}

func TestUndoRuns(t *testing.T) {
	c := newFake()
	b := &fakeBackend{undo: func(_ context.Context, force bool, emit func(AgentEvent)) TurnEnd {
		if !force {
			emit(AgentEvent{Kind: AgentUndoAsk, List: []string{"changed since: f.txt"}})
			return TurnEnd{}
		}
		emit(AgentEvent{Kind: AgentUndone, Text: "fix the parser"})
		return TurnEnd{Note: "undid the last turn: 1 file(s) restored"}
	}}
	done := runAsync(c, b)
	say(c, "/undo")
	waitOut(t, c, "enter undo anyway")
	c.send(key(KeyEnter, 0))
	waitOut(t, c, "fix the parser")
	c.send(ctrlCEv) // clears the input the undo filled
	quitRun(t, c, done)
}
