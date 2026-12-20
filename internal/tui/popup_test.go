package tui

import (
	"testing"
)

// typeIn sends each rune of text through Update and returns the state and the effects' NeedFiles count.
func typeIn(s State, text string) (State, int) {
	need := 0
	for _, r := range text {
		var ef Effect
		s, ef = Update(s, Event{Key: KeyRune, Rune: r}, t0)
		if ef.NeedFiles {
			need++
		}
	}
	return s, need
}

func press(s State, k Key, m Mod) (State, Effect) { return Update(s, key(k, m), t0) }

func TestSlashOpensAndFilters(t *testing.T) {
	s, _ := typeIn(st(), "/")
	if s.Pop.Kind != PopSlash || len(s.Pop.Items) != 12 {
		t.Fatal("/ must open all commands", s.Pop)
	}
	if s, _ = typeIn(s, "cl"); s.Pop.Kind != PopSlash || s.Pop.Items[0].Name != "clear" || s.Pop.Query != "cl" {
		t.Fatal(s.Pop)
	}
}

func TestSlashOnlyAtStart(t *testing.T) {
	for _, in := range []string{" /", "a/"} {
		if s, _ := typeIn(st(), in); s.Pop.Kind != PopNone {
			t.Errorf("%q opened %v", in, s.Pop.Kind)
		}
	}
}

func TestSlashPathIsMessage(t *testing.T) {
	s, _ := typeIn(st(), "/tmp/x is big")
	if s.Pop.Kind != PopNone {
		t.Fatal("space must close the popup")
	}
	if _, ef := press(s, KeyEnter, 0); ef.Submit != "/tmp/x is big" {
		t.Fatalf("%+v", ef)
	}
}

func TestPopupNavWraps(t *testing.T) {
	s, _ := typeIn(st(), "/")
	s, _ = press(s, KeyUp, 0)
	if s.Pop.Sel != 11 || s.Pop.Top != 2 {
		t.Fatal(s.Pop.Sel, s.Pop.Top)
	}
	s, _ = press(s, KeyDown, 0)
	if s.Pop.Sel != 0 || s.Pop.Top != 0 {
		t.Fatal(s.Pop.Sel, s.Pop.Top)
	}
}

func TestPopupEscKeepsInput(t *testing.T) {
	s, _ := typeIn(st(), "/he")
	s, _ = press(s, KeyEsc, 0)
	if s.Pop.Kind != PopNone || s.Input.Text() != "/he" {
		t.Fatal(s.Pop.Kind, s.Input.Text())
	}
	if s, _ = press(s, KeyRight, 0); s.Pop.Kind != PopNone {
		t.Fatal("stays closed until the text changes")
	}
	if s, _ = typeIn(s, "l"); s.Pop.Kind != PopSlash {
		t.Fatal("a change reopens it")
	}
}

func TestPopupTabFills(t *testing.T) {
	s, _ := typeIn(st(), "/he")
	s, _ = press(s, KeyTab, 0)
	if s.Input.Text() != "/help " || s.Input.Cur != 6 || s.Pop.Kind != PopNone || s.Agent != "Build" {
		t.Fatal(s.Input.Text(), s.Pop.Kind, s.Agent)
	}
}

func TestPaletteCtrlP(t *testing.T) {
	s, _ := typeIn(st(), "draft")
	s, _ = Update(s, Event{Key: KeyRune, Rune: 'p', Mod: ModCtrl}, t0)
	if s.Pop.Kind != PopPalette {
		t.Fatal(s.Pop.Kind)
	}
	s, _ = typeIn(s, "exx")
	s, _ = press(s, KeyBackspace, 0)
	if s.Pop.Query != "ex" || s.Input.Text() != "draft" {
		t.Fatal(s.Pop.Query, s.Input.Text())
	}
	s, ef := press(s, KeyEnter, 0)
	if !ef.Quit || s.Input.Text() != "draft" {
		t.Fatalf("%+v %q", ef, s.Input.Text())
	}
}

func TestTabSwitchesAgent(t *testing.T) {
	s := st()
	for _, want := range []string{"Plan", "Build"} {
		if s, _ = press(s, KeyTab, 0); s.Agent != want {
			t.Fatal(s.Agent)
		}
	}
	if s, _ = press(s, KeyTab, ModShift); s.Agent != "Plan" {
		t.Fatal("shift+tab", s.Agent)
	}
}

func TestAtOpensFiles(t *testing.T) {
	s, need := typeIn(st(), "see @")
	if need != 1 || s.Files == nil {
		t.Fatal("first @ asks for the files once", need)
	}
	s = withFiles(s, []string{"internal/tui/app.go", "README.md"})
	if s.Pop.Kind != PopFiles || len(s.Pop.Items) != 2 {
		t.Fatal("files arriving reopen the popup", s.Pop)
	}
	if s, need = typeIn(s, "in"); need != 0 || s.Pop.Kind != PopFiles || s.Pop.Items[0].Name != "internal/tui/app.go" {
		t.Fatal(need, s.Pop)
	}
}

func TestAtTabInserts(t *testing.T) {
	s := withFiles(st(), []string{"internal/tui/app.go"})
	s, _ = typeIn(s, "see @app")
	s, _ = press(s, KeyTab, 0)
	if s.Input.Text() != "see @internal/tui/app.go " || s.Pop.Kind != PopNone {
		t.Fatal(s.Input.Text())
	}
	if s, _ = typeIn(s, "x@"); s.Pop.Kind != PopNone {
		t.Fatal("@ inside a word is not a file mention")
	}
}

func TestNoticeClears(t *testing.T) {
	s := st()
	s.Notice = "hi"
	if s, _ = press(s, KeyLeft, 0); s.Notice != "" {
		t.Fatal(s.Notice)
	}
}

func TestHelpModal(t *testing.T) {
	s := st()
	s.Help = true
	if s, _ = typeIn(s, "x"); !s.Help || s.Input.Text() != "" {
		t.Fatal("help ignores other keys")
	}
	if s, _ = press(s, KeyEsc, 0); s.Help {
		t.Fatal("esc closes help")
	}
}
