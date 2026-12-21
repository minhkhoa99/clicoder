package tui

import (
	"context"
	"strconv"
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

// The cut starts at the undone turn's own entry: a later attempt that never reached the model goes too, and
// a custom command comes back as typed.
func TestUndoneSkipsLost(t *testing.T) {
	s := chatSt([]Entry{
		{Kind: EntryUser, Text: "one"},
		{Kind: EntryAI, Text: "a"},
		{Kind: EntryUser, Text: "expanded prompt", Typed: "/fix it"},
		{Kind: EntryAI, Text: "b"},
		{Kind: EntryUser, Text: "failed"},
	})
	s = OnAgent(s, AgentEvent{Kind: AgentEnd, End: TurnEnd{Lost: true, Note: "error: x", Err: true}}, t0)
	if !s.Log[4].Lost {
		t.Fatal("the attempt is marked")
	}
	s = OnAgent(s, AgentEvent{Kind: AgentUndone, Text: "expanded prompt"}, t0)
	if s.Input.Text() != "/fix it" || len(s.Log) != 2 {
		t.Fatalf("%q %+v", s.Input.Text(), s.Log)
	}
}

// "!" blocks after the undone turn stay: their output still goes with the next message.
func TestUndoneKeepsBang(t *testing.T) {
	s := chatSt([]Entry{
		{Kind: EntryUser, Text: "one"},
		{Kind: EntryAI, Text: "a"},
		{Kind: EntryTool, Tool: "Bash", Arg: "ls", ID: "user-1", Done: true},
	})
	s = OnAgent(s, AgentEvent{Kind: AgentUndone, Text: "one"}, t0)
	if len(s.Log) != 1 || s.Log[0].ID != "user-1" {
		t.Fatalf("%+v", s.Log)
	}
}

func TestConfirmCtrlC(t *testing.T) {
	s := chatSt([]Entry{{Kind: EntryUser, Text: "hi"}})
	s.Confirm = []string{"changed since: f.txt"}
	s, ef := Update(s, ctrlCEv, t0)
	if s.Confirm != nil || ef != (Effect{}) {
		t.Fatalf("%+v %+v", s.Confirm, ef)
	}
}

// Many warnings: the panel keeps its key line and says how many it left out.
func TestConfirmOverflow(t *testing.T) {
	s := chatSt([]Entry{{Kind: EntryUser, Text: "hi"}})
	for i := range 60 {
		s.Confirm = append(s.Confirm, "changed since: f"+strconv.Itoa(i))
	}
	out := View(s, t0).String()
	if !strings.Contains(out, "enter undo anyway · esc cancel") || !strings.Contains(out, "more") {
		t.Fatal(out)
	}
}
