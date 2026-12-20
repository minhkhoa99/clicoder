package tui

import (
	"clicoder/internal/model"
	"encoding/json"
	"testing"
)

func stAI() State {
	s := st()
	s.HasAI = true
	return s
}

func TestSubmitStartsTurn(t *testing.T) {
	s := stAI()
	s.Mode = model.PermPlan
	s, ef := enter(s, "fix it")
	if ef.Turn != "fix it" || ef.Submit != "fix it" || !s.Busy || !s.Follow {
		t.Fatalf("%+v busy %v", ef, s.Busy)
	}
	if len(s.Log) != 1 || s.Log[0] != (Entry{Kind: EntryUser, Text: "fix it", Mode: model.PermPlan}) {
		t.Fatalf("%+v", s.Log)
	}
	if _, ef = enter(st(), "echo"); ef.Turn != "" || ef.Submit != "echo" {
		t.Fatal("without the AI a message is only echoed", ef)
	}
}

func TestSubmitWhileBusy(t *testing.T) {
	s := stAI()
	s.Busy = true
	s, ef := enter(s, "more")
	if ef.Turn != "" || s.Notice != busyNotice || s.Input.Text() != "more" || len(s.Log) != 0 {
		t.Fatalf("%+v %q", ef, s.Input.Text())
	}
	for _, cmd := range []string{"/new", "/compact", "/init"} {
		s2, ef := enter(stBusy(), cmd)
		if ef.Turn != "" || ef.Compact || ef.Reset || s2.Notice != busyNotice || s2.Input.Text() != cmd {
			t.Errorf("%s while busy: %+v %q", cmd, ef, s2.Input.Text())
		}
	}
	if s2, _ := enter(stBusy(), "/help"); !s2.Help {
		t.Fatal("local commands still work while busy")
	}
}

func stBusy() State {
	s := stAI()
	s.Busy = true
	return s
}

func TestEscCancels(t *testing.T) {
	if _, ef := press(stBusy(), KeyEsc, 0); !ef.Cancel {
		t.Fatal("esc stops the turn")
	}
	if _, ef := press(stAI(), KeyEsc, 0); ef.Cancel {
		t.Fatal("esc when idle cancels nothing")
	}
	s, _ := typeIn(stBusy(), "/")
	if s, ef := press(s, KeyEsc, 0); ef.Cancel || s.Pop.Kind != PopNone {
		t.Fatal("esc closes a popup first")
	}
}

func TestCtrlCBusy(t *testing.T) {
	s, _ := typeIn(stBusy(), "draft")
	s, ef := Update(s, ctrlCEv, t0)
	if ef.Cancel || s.Input.Text() != "" {
		t.Fatal("ctrl+c clears the input first")
	}
	s, ef = Update(s, ctrlCEv, t0)
	if !ef.Cancel || ef.Quit || !s.QuitAt.IsZero() {
		t.Fatal("then it stops the turn, without arming exit", ef)
	}
}

func TestOnAgentStreams(t *testing.T) {
	s := stBusy()
	s.Follow = true
	for _, c := range []string{"Hel", "lo", "!"} {
		s = OnAgent(s, AgentEvent{Kind: AgentText, Text: c}, t0)
	}
	s = OnAgent(s, AgentEvent{Kind: AgentTool, Tool: "read", Input: json.RawMessage(`{"path":"a.go"}`)}, t0)
	s = OnAgent(s, AgentEvent{Kind: AgentText, Text: "done"}, t0)
	want := []Entry{
		{Kind: EntryAI, Text: "Hello!"}, {Kind: EntryTool, Tool: "Read", Arg: "a.go"}, {Kind: EntryAI, Text: "done"},
	}
	if len(s.Log) != 3 || s.Log[0] != want[0] || s.Log[1] != want[1] || s.Log[2] != want[2] || s.NewBelow {
		t.Fatalf("%+v", s.Log)
	}
	s.Follow = false
	if s = OnAgent(s, AgentEvent{Kind: AgentText, Text: "x"}, t0); !s.NewBelow {
		t.Fatal("scrolled up: new text is flagged")
	}
}

func TestOnAgentDoesNotAlias(t *testing.T) {
	s := OnAgent(stBusy(), AgentEvent{Kind: AgentText, Text: "a"}, t0)
	before := s
	_ = OnAgent(s, AgentEvent{Kind: AgentText, Text: "b"}, t0)
	if before.Log[0].Text != "a" {
		t.Fatal("an earlier state changed")
	}
}

func TestAskKeys(t *testing.T) {
	cases := []struct {
		ev           Event
		reply, allow bool
		cancel, open bool
	}{
		{Event{Key: KeyRune, Rune: 'y'}, true, true, false, false},
		{Event{Key: KeyEnter}, false, false, false, true},
		{Event{Key: KeyRune, Rune: 'n'}, true, false, false, false},
		{Event{Key: KeyEsc}, true, false, false, false},
		{ctrlCEv, true, false, true, false},
		{Event{Key: KeyRune, Rune: 'x'}, false, false, false, true},
	}
	for _, c := range cases {
		s, _ := typeIn(stBusy(), "draft")
		s = OnAgent(s, AgentEvent{Kind: AgentAsk, Tool: "shell", Input: json.RawMessage(`{"command":"go test"}`)}, t0)
		if s.Ask == nil || *s.Ask != (Ask{Tool: "Bash", Arg: "go test"}) {
			t.Fatal(s.Ask)
		}
		s, ef := Update(s, c.ev, t0.Add(askGrace))
		if ef.Reply != c.reply || ef.Allow != c.allow || ef.Cancel != c.cancel || (s.Ask != nil) != c.open {
			t.Errorf("%+v: %+v ask %v", c.ev, ef, s.Ask)
		}
		if s.Input.Text() != "draft" {
			t.Errorf("%+v: the input is kept, got %q", c.ev, s.Input.Text())
		}
	}
}

func TestTurnEndNote(t *testing.T) {
	s := OnAgent(stBusy(), AgentEvent{Kind: AgentAsk, Tool: "edit"}, t0)
	end := TurnEnd{Status: Status{Tokens: 12}, Note: "error: down", Err: true}
	s = OnAgent(s, AgentEvent{Kind: AgentEnd, End: end}, t0)
	last := s.Log[len(s.Log)-1]
	if s.Busy || s.Ask != nil || s.Status.Tokens != 12 || last != (Entry{Kind: EntryErr, Text: "error: down"}) {
		t.Fatalf("%+v", s)
	}
	s = OnAgent(stBusy(), AgentEvent{Kind: AgentEnd, End: TurnEnd{Note: "[cancelled]"}}, t0)
	if s.Log[0].Kind != EntryNote {
		t.Fatal(s.Log)
	}
	if s = OnAgent(stBusy(), AgentEvent{Kind: AgentEnd}, t0); len(s.Log) != 0 {
		t.Fatal("no note, no entry")
	}
	s = OnAgent(stAI(), AgentEvent{Kind: AgentWarn, Text: "warning: x"}, t0)
	if s.Notice != "warning: x" || s.NoticeAt != t0 {
		t.Fatal(s.Notice)
	}
}

func TestToolLine(t *testing.T) {
	cases := []struct {
		name, input, tool, arg string
	}{
		{"shell", `{"command":"go test\n./..."}`, "Bash", "go test ./..."},
		{"read", `{"path":"a.go","offset":3}`, "Read", "a.go"},
		{"grep", `{"pattern":"func x"}`, "Grep", "func x"},
		{"task › read", `{"path":"b"}`, "Task › Read", "b"},
		{"skill", `{"name":"tdd"}`, "Skill", "tdd"},
		{"write", `{}`, "Write", ""},
		{"edit", `not json`, "Edit", ""},
	}
	for _, c := range cases {
		if tool, arg := toolLine(c.name, json.RawMessage(c.input)); tool != c.tool || arg != c.arg {
			t.Errorf("%s %s: %q %q", c.name, c.input, tool, arg)
		}
	}
}

func TestCommandsNowRun(t *testing.T) {
	s, ef := enter(stAI(), "/init")
	if ef.Turn != initPrompt || ef.Typed != "/init" || !s.Busy || s.Log[0].Text != "/init" {
		t.Fatalf("%+v %+v", ef, s.Log)
	}
	s = stAI()
	s.Log, s.Status.Tokens = []Entry{{Kind: EntryUser, Text: "a"}}, 9
	if s, ef = enter(s, "/new"); !ef.Reset || s.Log != nil || s.Status.Tokens != 0 {
		t.Fatalf("%+v", ef)
	}
	if s, ef = enter(stAI(), "/compact"); !ef.Compact || !s.Busy {
		t.Fatalf("%+v", ef)
	}
	if s, _ = enter(stAI(), "/models"); s.Notice != "/models is not available yet (phase 3)" {
		t.Fatal(s.Notice)
	}
	if s, ef = enter(st(), "/compact"); ef.Compact || s.Notice != "/compact is not available yet (phase 3)" {
		t.Fatal("without the AI", s.Notice)
	}
}

func TestCustomCommandTurn(t *testing.T) {
	s := stAI()
	s.Commands = append(s.Commands, Item{Name: "review", Prompt: "Review $ARGUMENTS.", Kind: ItemCustom})
	s, ef := enter(s, "/review parser")
	if ef.Turn != "Review parser." || ef.Typed != "/review parser" || !s.Busy {
		t.Fatalf("%+v", ef)
	}
}
