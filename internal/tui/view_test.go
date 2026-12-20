package tui

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestViewWelcome(t *testing.T) {
	f := View(st(), t0)
	out := f.String()
	for _, want := range []string{
		`Ask anything... "What is the tech stack of this project?"`,
		"Build  claude-opus-5-5  Anthropic", "shift+tab mode   ctrl+p commands", "~/app", "v0.1.0", "▄▀▀ █   ▀█▀",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	rows := strings.Split(out, "\n")
	if !strings.HasSuffix(rows[23], "v0.1.0") || !strings.HasPrefix(strings.TrimLeft(rows[23], " "), "~/app") {
		t.Fatal(rows[23])
	}
	if f.CX < 0 {
		t.Fatal("cursor hidden on welcome screen")
	}
}

func TestViewWelcomeCentered(t *testing.T) {
	rows := strings.Split(View(st(), t0).String(), "\n")
	logo, hint := -1, -1
	for i, r := range rows {
		if strings.Contains(r, "▄▀▀ █") {
			logo = i
		}
		if strings.Contains(r, "ctrl+p commands") {
			hint = i
		}
	}
	// block = 3 logo + 1 gap + 5 box (padded) + 1 gap + 1 hint = 11 rows in 24: top row 6
	if logo != 6 || hint != 16 {
		t.Fatal(logo, hint)
	}
}

func TestViewNarrowFallsBackToWord(t *testing.T) {
	s := st()
	s.W = 40
	out := View(s, t0).String()
	if !strings.Contains(out, "CLICODER") || strings.Contains(out, "▄▀▀") {
		t.Fatal(out)
	}
}

func TestViewTinySizes(t *testing.T) {
	for _, wh := range [][2]int{{0, 0}, {1, 1}, {10, 3}, {20, 5}} {
		s := st()
		s.W, s.H = wh[0], wh[1]
		f := View(s, t0)
		s.Msgs = []string{"x"}
		g := View(s, t0)
		for _, fr := range []*Frame{f, g} {
			if fr.CX >= 0 && (fr.CX >= fr.W || fr.CY >= fr.H || fr.CY < 0) {
				t.Errorf("%v: cursor %d,%d outside frame", wh, fr.CX, fr.CY)
			}
		}
	}
}

func TestViewChat(t *testing.T) {
	s := st()
	s.Msgs = []string{"first", "second"}
	s.Status = Status{Tokens: 12400, Ctx: 0.09, Cache: 0.81}
	rows := strings.Split(View(s, t0).String(), "\n")
	if !strings.Contains(rows[23], "12.4k tok · ctx 9% · cache 81%") {
		t.Fatalf("status: %q", rows[23])
	}
	if !strings.Contains(rows[22], "Build  claude-opus-5-5  Anthropic") {
		t.Fatalf("agent row: %q", rows[22])
	}
	top := strings.Join(rows[:20], "\n")
	if !strings.Contains(top, "┃ second") || strings.Index(top, "first") > strings.Index(top, "second") {
		t.Fatal("messages not shown in order:\n" + top)
	}
}

func TestViewChatWrapsAndClips(t *testing.T) {
	s := st()
	s.W, s.H = 20, 8
	s.Msgs = []string{"old", "a long message that wraps"}
	out := View(s, t0).String()
	if strings.Contains(out, "old") || !strings.Contains(out, "┃ that wraps") {
		t.Fatal(out)
	}
}

func TestViewQuitHint(t *testing.T) {
	s := st()
	s.Msgs = []string{"x"}
	s.QuitAt = t0.Add(time.Second)
	if !strings.Contains(View(s, t0).String(), "ctrl+c again to exit") {
		t.Fatal("hint missing")
	}
	if strings.Contains(View(s, t0.Add(2*time.Second)).String(), "ctrl+c again") {
		t.Fatal("hint not expired")
	}
}

func TestInputGrowsToSixRows(t *testing.T) {
	s := st()
	s.Msgs = []string{"x"}
	s.Input = typeText(Editor{}, strings.Repeat("line\n", 20)+"end")
	if n := inputRows(s, 78); n != 6 {
		t.Fatal(n)
	}
	f := View(s, t0)
	if !strings.Contains(f.String(), "end") || f.CY != 21-1 {
		t.Fatalf("cursor row %d\n%s", f.CY, f.String())
	}
}

func TestStatusText(t *testing.T) {
	got := statusText(Status{Tokens: 999, Cost: 0.0314, HasCost: true})
	if got != "999 tok · $0.031 · ctx 0% · cache 0%" {
		t.Fatal(got)
	}
}

func TestViewFillsBackground(t *testing.T) {
	f := View(st(), t0)
	if f.Cells[0].St.BG != colBG {
		t.Fatal("screen background not filled")
	}
}

func BenchmarkFirstFrame(b *testing.B) {
	s := st()
	s.W, s.H = 200, 50
	for b.Loop() {
		Paint(nil, View(s, t0), ColorTrue)
	}
}

func TestViewLongCwdKeepsVersion(t *testing.T) {
	s := st()
	s.W, s.Cwd, s.Version = 30, "~/projects/a/very/long/path/to/app", "v1.2.3"
	last := strings.Split(View(s, t0).String(), "\n")[s.H-1]
	if !strings.HasSuffix(last, "v1.2.3") || !strings.Contains(last, "…") || !strings.Contains(last, "to/app") {
		t.Fatalf("%q", last)
	}
	s.Msgs, s.QuitAt, s.Status.Tokens = []string{"x"}, t0.Add(time.Second), 123456
	last = strings.Split(View(s, t0).String(), "\n")[s.H-1]
	if !strings.HasSuffix(last, " "+quitHint) || strings.Count(last, "ctrl+c") != 1 || !strings.HasPrefix(last, " 123") {
		t.Fatalf("%q", last)
	}
}

func BenchmarkFirstFrameCommands(b *testing.B) {
	s := st()
	s.W, s.H = 200, 50
	var custom []Item
	for i := range 30 {
		custom = append(custom, Item{Name: "cmd-" + strconv.Itoa(i), Desc: "a custom command", Kind: ItemCustom})
	}
	s.Commands, _ = mergeCommands(builtinCommands(), custom)
	s, _ = typeIn(s, "/c")
	for b.Loop() {
		Paint(nil, View(s, t0), ColorTrue)
	}
}
