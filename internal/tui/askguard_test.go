package tui

import (
	"encoding/json"
	"testing"
)

func askEv() AgentEvent {
	return AgentEvent{Kind: AgentAsk, Tool: "shell", Input: json.RawMessage(`{"command":"rm -rf build"}`)}
}

// An ask closes whatever covers its row, so the key that answers it is pressed with the prompt in sight.
func TestAskClosesOverlays(t *testing.T) {
	for name, open := range map[string]func(State) State{
		"slash": func(s State) State { s, _ = typeIn(s, "/"); return s },
		"files": func(s State) State { s, _ = typeIn(s, "@"); return s },
		"help":  func(s State) State { s.Help = true; return s },
	} {
		s := open(stBusy())
		s.Log = entries("hi")
		s = OnAgent(s, askEv(), t0)
		if s.Pop.Kind != PopNone || s.Help || rowOf(View(s, t0), "Bash rm -rf build") < 0 {
			t.Errorf("%s: pop %v help %v", name, s.Pop.Kind, s.Help)
		}
	}
}

// /clear during a turn keeps the chat screen, so the ask row and "esc interrupt" still show.
func TestClearWhileBusyKeepsChat(t *testing.T) {
	s := stBusy()
	s.Log = entries("hi")
	s, _ = enter(s, "/clear")
	s = OnAgent(s, askEv(), t0)
	f := View(s, t0)
	if rowOf(f, "1 Allow once") < 0 || rowOf(f, "esc interrupt") < 0 {
		t.Fatal(f.String())
	}
}

// Keys typed for the next message must not answer an ask that just appeared, and Enter never allows.
func TestAskGrace(t *testing.T) {
	y := Event{Key: KeyRune, Rune: '1'}
	s := OnAgent(stBusy(), askEv(), t0)
	if s2, ef := Update(s, y, t0.Add(askGrace/2)); ef.Reply || s2.Ask == nil {
		t.Fatal("y inside the grace period answered", ef)
	}
	if _, ef := Update(s, Event{Key: KeyEnter}, t0.Add(2*askGrace)); ef.Reply {
		t.Fatal("Enter answered", ef)
	}
	if _, ef := Update(s, y, t0.Add(askGrace)); !ef.Reply || !ef.Approval.Allow {
		t.Fatal("y after the grace period", ef)
	}
	if _, ef := Update(s, ctrlCEv, t0); !ef.Reply || !ef.Cancel || ef.Approval.Allow {
		t.Fatal("ctrl+c stops at once", ef)
	}
}

func TestTranscriptRowsCached(t *testing.T) {
	e := Entry{Kind: EntryAI, Text: "# t\n\nsome *text*"}
	a, b := entryRows(e, 40, false), entryRows(e, 40, false)
	if &a[0][0] != &b[0][0] {
		t.Fatal("a finished entry is rendered once per width")
	}
	if c := entryRows(e, 40, true); len(c) > 0 && len(a) > 0 && &c[0][0] == &a[0][0] {
		t.Fatal("a streaming entry is rendered fresh")
	}
}
