package tui

import (
	"clicoder/internal/model"
	"encoding/json"
	"strings"
	"testing"
)

func shellAsk(cmd, pattern string) AgentEvent {
	in, _ := json.Marshal(map[string]string{"command": cmd})
	return AgentEvent{Kind: AgentAsk, Tool: "shell", Input: in, Pattern: pattern}
}

// editAsked is an edit's block (with its diff) and its ask, as a turn sends them.
func editAsked(s State) State {
	ev := toolEv("e1", "edit", `{"path":"f.txt","old":"b","new":"c"}`)
	ev.Before, ev.After, ev.Preview = "a\nb\n", "a\nc\n", true
	s = OnAgent(s, ev, t0)
	return OnAgent(s, AgentEvent{Kind: AgentAsk, Tool: "edit", Input: ev.Input}, t0)
}

func r(c rune) Event { return Event{Key: KeyRune, Rune: c} }

// keys presses evs after the grace period and stops at the first answer.
func keys(s State, evs ...Event) (State, Effect) {
	var ef Effect
	for _, ev := range evs {
		if s, ef = Update(s, ev, t0.Add(askGrace)); ef.Reply {
			break
		}
	}
	return s, ef
}

var (
	down     = Event{Key: KeyDown}
	enterKey = Event{Key: KeyEnter}
)

func TestAskDialogKeys(t *testing.T) {
	base := OnAgent(stBusy(), shellAsk("npm test", "npm test*"), t0)
	cases := []struct {
		name string
		evs  []Event
		want model.Approval
	}{
		{"1", []Event{r('1')}, model.Approval{Allow: true}},
		{"2", []Event{r('2')}, model.Approval{Allow: true, Always: true}},
		{"3", []Event{r('3')}, model.Approval{}},
		{"down enter", []Event{down, enterKey}, model.Approval{Allow: true, Always: true}},
		{"esc", []Event{{Key: KeyEsc}}, model.Approval{}},
	}
	for _, c := range cases {
		s, ef := keys(base, c.evs...)
		if !ef.Reply || ef.Approval != c.want || s.Ask != nil {
			t.Errorf("%s: %+v ask %v", c.name, ef, s.Ask)
		}
	}
	if s, ef := keys(base, enterKey); ef.Reply || s.Ask == nil {
		t.Fatal("enter alone, without picking with ↑↓, answers nothing")
	}
}

func TestAskDialogReason(t *testing.T) {
	s, _ := typeIn(stBusy(), "draft")
	s = editAsked(s)
	s, _ = keys(s, down, down, Event{Key: KeyTab}, r('u'), r('s'), r('e'))
	if s.Ask == nil || !s.Ask.Reasoning || s.Input.Text() != "use" {
		t.Fatalf("reason mode: %+v %q", s.Ask, s.Input.Text())
	}
	back, _ := keys(s, Event{Key: KeyEsc})
	if back.Ask == nil || back.Ask.Reasoning || back.Input.Text() != "draft" {
		t.Fatalf("esc goes back to the options: %+v %q", back.Ask, back.Input.Text())
	}
	s, ef := keys(s, r(' '), r('v'), r('e'), r('t'), enterKey)
	if !ef.Reply || ef.Approval != (model.Approval{Reason: "use vet"}) || s.Input.Text() != "draft" || s.Ask != nil {
		t.Fatalf("%+v %q", ef, s.Input.Text())
	}
}

func TestAskDialogShellPattern(t *testing.T) {
	s := OnAgent(stBusy(), shellAsk("npm test -- -x", "npm test*"), t0)
	if rowOf(View(s, t0), "2 Always allow npm test* this session") < 0 {
		t.Fatal(View(s, t0).String())
	}
	s = OnAgent(stBusy(), shellAsk("a; b", ""), t0)
	f := View(s, t0)
	if rowOf(f, "Always") >= 0 || rowOf(f, "1 Allow once") < 0 || rowOf(f, "3 Deny") < 0 {
		t.Fatal(f.String())
	}
	if _, ef := keys(s, r('2')); ef.Reply {
		t.Fatal("no option 2")
	}
	if _, ef := keys(s, down, enterKey); !ef.Reply || ef.Approval.Allow {
		t.Fatal("down goes to deny", ef)
	}
	s = editAsked(stBusy())
	if rowOf(View(s, t0), "2 Always allow edits this session") < 0 {
		t.Fatal(View(s, t0).String())
	}
}

func TestAskDialogDiffPreview(t *testing.T) {
	s := editAsked(stBusy())
	f := View(s, t0)
	top := rowOf(f, "Edit f.txt")
	y := rowOf(f, "1 Allow once")
	if top < 0 || y < top || cell(f, 1, top).St.BG != colInputBG {
		t.Fatal(f.String())
	}
	var inBox []string
	for _, row := range strings.Split(f.String(), "\n")[top:y] {
		inBox = append(inBox, strings.TrimSpace(row))
	}
	got := strings.Join(inBox, "|")
	if !strings.Contains(got, "2 - b|2 + c") {
		t.Fatalf("%q", got)
	}
}

func TestAskDialogEscapesCommand(t *testing.T) {
	s := OnAgent(stBusy(), shellAsk("echo a\x1b[2Jb", ""), t0)
	if out := View(s, t0).String(); !strings.Contains(out, `echo a\x1b[2Jb`) {
		t.Fatal(out)
	}
}

func TestAskDialogGrace(t *testing.T) {
	s := OnAgent(stBusy(), shellAsk("ls", "ls*"), t0)
	if _, ef := Update(s, r('1'), t0.Add(askGrace/2)); ef.Reply {
		t.Fatal("a key inside the grace period answered")
	}
}
