package tui

import (
	"strconv"
	"testing"
)

func notes(n int) []Entry {
	var log []Entry
	for i := range n {
		log = append(log, Entry{Kind: EntryNote, Text: "note " + strconv.Itoa(i)})
	}
	return log
}

func chatSt(log []Entry) State {
	s := stAI()
	s.W, s.H, s.Log, s.Follow = 80, 24, log, true
	return s
}

func TestWheelScrolls(t *testing.T) {
	s := chatSt(notes(50))
	bottom := len(transcriptRows(s, s.W)) - chatAreaH(s)
	s, _ = Update(s, Event{Key: KeyWheelUp}, t0)
	if s.Follow || s.Top != bottom-3 {
		t.Fatalf("follow %v top %d bottom %d", s.Follow, s.Top, bottom)
	}
	s, _ = Update(s, Event{Key: KeyWheelDown}, t0)
	if !s.Follow || s.Top != bottom {
		t.Fatalf("follow %v top %d", s.Follow, s.Top)
	}
	s, _ = Update(s, Event{Key: KeyWheelDown}, t0)
	if !s.Follow || s.Top != bottom {
		t.Fatalf("past the end: follow %v top %d", s.Follow, s.Top)
	}
}

func click(s State, y int) State {
	s, _ = Update(s, Event{Key: KeyClick, X: 5, Y: y}, t0)
	return s
}

func TestClickOpensTool(t *testing.T) {
	tl := toolEntry(toolEv("t1", "shell", `{"command":"ls"}`))
	tl.Done, tl.Out = true, "a\nb"
	s := chatSt([]Entry{{Kind: EntryUser, Text: "hi"}, tl})
	areaH := chatAreaH(s)
	if s = click(s, areaH-1); !s.Log[1].Open {
		t.Fatal("a click on the block opens it")
	}
	total := len(transcriptRows(s, s.W))
	if s = click(s, areaH-total); s.Log[1].Open != true { // the user's row
		t.Fatal("a click on the user's message changes nothing")
	}
	if s = click(s, areaH+1); !s.Log[1].Open { // the input box
		t.Fatal("a click on the input box changes nothing")
	}
	if s = click(s, areaH-total+2); s.Log[1].Open { // the block's first row
		t.Fatal("a second click closes it")
	}
}

func TestClickScrolled(t *testing.T) {
	tl := toolEntry(toolEv("t1", "shell", `{"command":"ls"}`))
	s := chatSt(append([]Entry{tl}, notes(40)...))
	s.Follow, s.Top = false, 0
	if s = click(s, 0); !s.Log[0].Open {
		t.Fatal("the top row is the block")
	}
	s.Top = 2
	if s = click(s, 0); !s.Log[0].Open {
		t.Fatal("scrolled past the block: the click is on a note")
	}
}

func TestMouseOnWelcome(t *testing.T) {
	s := chatSt(nil)
	s2, ef := Update(s, Event{Key: KeyWheelUp}, t0)
	if s2.Top != s.Top || s2.Follow != s.Follow || ef != (Effect{}) {
		t.Fatal(s2.Top, s2.Follow)
	}
	click(s, 3)
}
