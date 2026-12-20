package tui

import (
	"clicoder/internal/model"
	"strings"
	"testing"
)

func cell(f *Frame, x, y int) Cell { return f.Cells[y*f.W+x] }

// rowOf is the first row whose text contains s, or -1.
func rowOf(f *Frame, s string) int {
	for y, r := range strings.Split(f.String(), "\n") {
		if strings.Contains(r, s) {
			return y
		}
	}
	return -1
}

// colOf is the column where s starts in row y (rows are one rune per column here).
func colOf(f *Frame, y int, s string) int {
	row := strings.Split(f.String(), "\n")[y]
	return len([]rune(row[:strings.Index(row, s)]))
}

func chatWith(text string) State {
	s := st()
	s.Msgs = []string{"hi"}
	s, _ = typeIn(s, text)
	return s
}

func TestPopupDraw(t *testing.T) {
	f := View(chatWith("/c"), t0)
	boxY := 23 - 3
	for i, name := range []string{"/clear", "/compact", "/connect"} {
		if y := rowOf(f, name); y != boxY-3+i {
			t.Fatalf("%s at row %d\n%s", name, y, f)
		}
	}
	sel := cell(f, 40, boxY-3)
	if sel.St.BG != colSelBG || sel.St.FG != colBlack {
		t.Fatalf("selected row %+v", sel.St)
	}
	x := colOf(f, boxY-2, "Summarize")
	if d := cell(f, x, boxY-2); d.St.FG != colGray || d.St.BG != colInputBG {
		t.Fatalf("description %+v", d.St)
	}
}

func TestPopupScrollbar(t *testing.T) {
	s := chatWith("/")
	s.Pop.Sel, s.Pop.Top = 11, 2
	f := View(s, t0)
	found := false
	for y := range f.H {
		found = found || cell(f, f.W-2, y).Ch == "┃"
	}
	if !found || rowOf(f, "/help ") != -1 || rowOf(f, "/exit") == -1 {
		t.Fatalf("12 items from Top 2: scrollbar, /exit shown, /help scrolled away\n%s", f)
	}
	if f := View(chatWith("/c"), t0); cell(f, f.W-2, 18).Ch == "┃" {
		t.Fatal("no scrollbar for 3 items")
	}
}

func TestPopupTinyHeight(t *testing.T) {
	s, _ := typeIn(st(), "/")
	s.H = 5
	if f := View(s, t0); rowOf(f, "/help") != -1 {
		t.Fatalf("welcome H=5 has no room\n%s", f)
	}
	s = chatWith("/")
	s.H = 4
	if f := View(s, t0); rowOf(f, "/help") != -1 {
		t.Fatalf("chat H=4 has no room\n%s", f)
	}
	s.H = 6
	if f := View(s, t0); rowOf(f, "/help") != 0 || rowOf(f, "/agents") != 1 {
		t.Fatalf("chat H=6: two rows\n%s", f)
	}
}

func TestPopupWelcomeHidesLogo(t *testing.T) {
	s, _ := typeIn(st(), "/")
	f := View(s, t0)
	if rowOf(f, "▄▀▀ █") != -1 || rowOf(f, "/help") == -1 {
		t.Fatalf("\n%s", f)
	}
}

func TestPaletteDraw(t *testing.T) {
	s := chatWith("")
	s, _ = Update(s, Event{Key: KeyRune, Rune: 'p', Mod: ModCtrl}, t0)
	s, _ = typeIn(s, "ex")
	f := View(s, t0)
	y := rowOf(f, "> ex")
	if y < 0 || rowOf(f, "/exit") != y+1 || f.CY != y {
		t.Fatalf("cursor %d,%d\n%s", f.CX, f.CY, f)
	}
}

func TestHelpDraw(t *testing.T) {
	s := st()
	s.Help = true
	s.Commands = append(s.Commands, Item{Name: "review", Desc: "Review it", Kind: ItemCustom})
	f := View(s, t0)
	for _, want := range []string{"ctrl+p", "/editor", "/review", "esc close", "ctrl+j"} {
		if rowOf(f, want) < 0 {
			t.Errorf("missing %q\n%s", want, f)
		}
	}
	if f.CX >= 0 {
		t.Fatal("cursor hidden under help")
	}
}

func TestPlanModeColor(t *testing.T) {
	s := st()
	s.Mode = model.PermPlan
	f := View(s, t0)
	y := rowOf(f, "Build  claude")
	x := colOf(f, y, "Build")
	if cell(f, x, y).St.FG != colOrange || cell(f, x-2, y).St.FG != colOrange || cell(f, x-2, y).Ch != "┃" {
		t.Fatalf("plan mode: agent name and border are orange\n%s", f)
	}
}

func TestNoticeDrawn(t *testing.T) {
	s := chatWith("")
	s.Notice = "unknown command /zz"
	f := View(s, t0)
	if y := rowOf(f, "unknown command /zz"); y != 19 || cell(f, 1, y).St.FG != colGray {
		t.Fatalf("chat: row above the box\n%s", f)
	}
	s.Msgs = nil
	f = View(s, t0)
	if rowOf(f, "unknown command /zz") < 0 || rowOf(f, "ctrl+p commands") >= 0 {
		t.Fatalf("welcome: in place of the key hints\n%s", f)
	}
}
