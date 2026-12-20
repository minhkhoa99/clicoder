package tui

import "testing"

func TestWelcomeBoxStaysWithPopup(t *testing.T) {
	before := rowOf(View(st(), t0), "Build  claude")
	s, _ := typeIn(st(), "/")
	f := View(s, t0)
	if after := rowOf(f, "Build  claude"); after != before || rowOf(f, "▄▀▀ █") != -1 {
		t.Fatalf("box row %d -> %d, logo hidden\n%s", before, after, f)
	}
}

func TestScrollbarOnSelectedRow(t *testing.T) {
	f := View(chatWith("/"), t0)
	y := rowOf(f, "/help")
	if c := cell(f, f.W-2, y); c.Ch != "┃" || c.St.BG != colSelBG {
		t.Fatalf("thumb on the selected row keeps the orange bar: %+v", c)
	}
}

func TestTinyDialogsHideCursor(t *testing.T) {
	s := st()
	s.W, s.H, s.Help = 8, 3, true
	if f := View(s, t0); f.CX >= 0 {
		t.Fatal("help too small to draw still hides the input cursor")
	}
	s.Help = false
	s, _ = Update(s, Event{Key: KeyRune, Rune: 'p', Mod: ModCtrl}, t0)
	s.W = 5
	if f := View(s, t0); f.CX >= 0 && f.CY == rowOf(f, "Build") {
		t.Fatal("palette too small to draw must not leave the cursor in the input")
	}
}
