package tui

import (
	"testing"
)

var ctrlCEv = Event{Key: KeyRune, Rune: 'c', Mod: ModCtrl}

func TestCtrlCClosesOverlay(t *testing.T) {
	s, _ := typeIn(st(), "my draft")
	s, _ = Update(s, Event{Key: KeyRune, Rune: 'p', Mod: ModCtrl}, t0)
	if s, _ = Update(s, ctrlCEv, t0); s.Pop.Kind != PopNone || s.Input.Text() != "my draft" {
		t.Fatal("ctrl+c closes the palette and keeps the draft:", s.Pop.Kind, s.Input.Text())
	}
	s.Help = true
	if s, _ = Update(s, ctrlCEv, t0); s.Help || s.Input.Text() != "my draft" {
		t.Fatal("ctrl+c closes help")
	}
	s.Notice = "old"
	if s, _ = Update(s, ctrlCEv, t0); s.Notice != "" {
		t.Fatal("ctrl+c clears the notice")
	}
}

func TestBuiltinArgsKeepInput(t *testing.T) {
	s, _ := enter(st(), "/compact keep the API notes")
	if s.Input.Text() != "/compact keep the API notes" || s.Notice == "" {
		t.Fatal("a not-yet command keeps the input:", s.Input.Text())
	}
	s, _ = enter(st(), "/help me")
	if !s.Help || s.Input.Text() != "/help me" {
		t.Fatal("a built-in ignoring its args keeps them in the input:", s.Input.Text())
	}
	if s, _ = enter(st(), "/help"); s.Input.Text() != "" {
		t.Fatal("no args: the input is cleared")
	}
}

func TestSlashArgsKeepNewlines(t *testing.T) {
	s := withCustom(st(), Item{Name: "review", Prompt: "Review $ARGUMENTS.", Kind: ItemCustom})
	s, _ = typeIn(s, "/review line1\nline2")
	if _, ef := press(s, KeyEnter, 0); ef.Submit != "Review line1\nline2." {
		t.Fatalf("%q", ef.Submit)
	}
	s, _ = typeIn(withCustom(st(), Item{Name: "review", Prompt: "R $ARGUMENTS", Kind: ItemCustom}), "/review\nmore")
	if _, ef := press(s, KeyEnter, 0); ef.Submit != "R more" {
		t.Fatalf("a newline right after the name separates it: %q", ef.Submit)
	}
}

func TestAtFillReplacesWholeToken(t *testing.T) {
	s := withFiles(st(), []string{"internal/tui/app.go"})
	s, _ = typeIn(s, "see @app.go now")
	for range len(".go now") {
		s, _ = press(s, KeyLeft, 0)
	}
	s, _ = press(s, KeyTab, 0)
	if s.Input.Text() != "see @internal/tui/app.go now" {
		t.Fatalf("%q", s.Input.Text())
	}
}

func TestPalettePaste(t *testing.T) {
	s, _ := Update(st(), Event{Key: KeyRune, Rune: 'p', Mod: ModCtrl}, t0)
	if s, _ = Update(s, Event{Key: KeyPaste, Text: "ex\nignored"}, t0); s.Pop.Query != "ex" {
		t.Fatalf("%q", s.Pop.Query)
	}
}

func TestHiddenPopupKeysWork(t *testing.T) {
	s := chatWith("/he")
	s.H = 4
	if f := View(s, t0); rowOf(f, "/help") != -1 {
		t.Fatal("no room: not drawn")
	}
	s, _ = press(s, KeyDown, 0)
	s, _ = press(s, KeyUp, 0)
	if s, _ = press(s, KeyEnter, 0); !s.Help {
		t.Fatal("Enter still picks the selected item")
	}
}
