package tui

import (
	"clicoder/internal/model"
	"fmt"
	"strings"
	"testing"
)

// The chat at 80×24 with a one-row input: transcript rows 0–18, the row above the box 19.
const areaRows, aboveBox = 19, 19

func longAI(n int) State {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "- l%03d\n", i)
	}
	s := stAI()
	s.Log = []Entry{{Kind: EntryAI, Text: b.String()}}
	return s
}

func TestTranscriptKinds(t *testing.T) {
	s := stAI()
	s.Log = []Entry{
		{Kind: EntryUser, Text: "hi", Mode: model.PermPlan},
		{Kind: EntryAI, Text: "**bold**"},
		{Kind: EntryTool, Tool: "Read", Arg: "a.go"},
		{Kind: EntryNote, Text: "[cancelled]"},
		{Kind: EntryErr, Text: "error: x"},
	}
	f := View(s, t0)
	y := rowOf(f, "hi")
	if c := cell(f, 1, y); c.Ch != "┃" || c.St.FG != colOrange || cell(f, 3, y).Ch != "h" {
		t.Fatalf("user row %q", c.Ch)
	}
	if rowOf(f, "bold") != y+2 || !cell(f, 3, y+2).St.Bold || cell(f, 3, y+2).Ch != "b" {
		t.Fatal("AI row: Markdown at column 3 after a blank row")
	}
	checks := []struct {
		text string
		fg   Color
	}{{"▸ Read a.go", colGray}, {"[cancelled]", colGray}, {"error: x", colRed}}
	for _, c := range checks {
		y := rowOf(f, c.text)
		if y < 0 || cell(f, 3, y).St.FG != c.fg || !strings.HasPrefix(strings.Split(f.String(), "\n")[y][3:], c.text) {
			t.Errorf("%q at row %d", c.text, y)
		}
	}
	if cell(f, 0, y).St.BG != colBG {
		t.Fatal("the transcript keeps the screen background")
	}
}

func TestTranscriptFollow(t *testing.T) {
	f := View(longAI(100), t0)
	if rowOf(f, "l099") != areaRows-1 || rowOf(f, "l000") >= 0 {
		t.Fatalf("last %d first %d", rowOf(f, "l099"), rowOf(f, "l000"))
	}
}

func TestScrollKeys(t *testing.T) {
	s := longAI(100) // 100 rows; the bottom page starts at 81
	steps := []struct {
		k      Key
		m      Mod
		top    int
		follow bool
	}{
		{KeyPgUp, 0, 64, false},
		{KeyPgUp, 0, 47, false},
		{KeyPgDn, 0, 64, false},
		{KeyPgDn, 0, 64, true},
		{KeyHome, ModCtrl, 0, false},
		{KeyPgUp, 0, 0, false},
		{KeyEnd, ModCtrl, 0, true},
	}
	for i, st := range steps {
		s, _ = press(s, st.k, st.m)
		if s.Follow != st.follow || !st.follow && s.Top != st.top {
			t.Fatalf("step %d: top %d follow %v", i, s.Top, s.Follow)
		}
	}
	s, _ = typeIn(s, "ab")
	if s, _ = press(s, KeyHome, 0); s.Input.Cur != 0 || !s.Follow {
		t.Fatal("plain home still moves the cursor")
	}
}

func TestScrolledStaysPut(t *testing.T) {
	s := longAI(100)
	s.Busy = true
	s, _ = press(s, KeyPgUp, 0)
	before := strings.Split(View(s, t0).String(), "\n")[:areaRows]
	s = OnAgent(s, AgentEvent{Kind: AgentText, Text: strings.Repeat("- more\n", 10)}, t0)
	f := View(s, t0)
	if after := strings.Split(f.String(), "\n")[:areaRows]; strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Fatal("new text moved a scrolled view")
	}
	if y := rowOf(f, "↓ new"); y != aboveBox || cell(f, f.W-2, y).Ch != "w" {
		t.Fatalf("↓ new at row %d", y)
	}
	if s, _ = press(s, KeyEnd, ModCtrl); s.NewBelow || rowOf(View(s, t0), "↓ new") >= 0 {
		t.Fatal("back at the bottom clears ↓ new")
	}
}

func TestStatusBusyHint(t *testing.T) {
	s := longAI(3)
	s.Busy = true
	if f := View(s, t0); rowOf(f, "esc interrupt") != 23 {
		t.Fatal(f.String())
	}
	s.Busy, s.QuitAt = false, t0.Add(1)
	if f := View(s, t0); rowOf(f, "esc interrupt") >= 0 || rowOf(f, quitHint) != 23 {
		t.Fatal(f.String())
	}
}

func TestAskRow(t *testing.T) {
	s := longAI(3)
	s.Busy, s.Ask = true, &Ask{Tool: "Bash", Arg: "go test"}
	f := View(s, t0)
	y := rowOf(f, "3 Deny")
	if y != aboveBox || rowOf(f, "▸ 1 Allow once") != aboveBox-1 || cell(f, 5, aboveBox-1).St.FG != colOrange {
		t.Fatalf("row %d\n%s", y, f.String())
	}
	s.Ask = &Ask{Tool: "Bash", Arg: strings.Repeat("x", 200)}
	if r := strings.Split(View(s, t0).String(), "\n")[aboveBox-3]; !strings.Contains(r, "…") {
		t.Fatal(r)
	}
}

func TestCtrlHomeDecoded(t *testing.T) {
	evs, _ := decodeVT([]byte("\x1b[1;5H\x1b[1;5F"))
	if len(evs) != 2 || evs[0] != (Event{Key: KeyHome, Mod: ModCtrl}) || evs[1] != (Event{Key: KeyEnd, Mod: ModCtrl}) {
		t.Fatal(evs)
	}
}
