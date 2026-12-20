package tui

import (
	"testing"
	"time"
)

var t0 = time.Unix(1000, 0)

func st() State {
	return State{
		W: 80, H: 24, Agent: "Build", Model: "claude-opus-5-5", Provider: "Anthropic", Cwd: "~/app",
		Version: "v0.1.0", Commands: builtinCommands(), Follow: true,
	}
}

func TestCtrlCTwiceQuits(t *testing.T) {
	c := Event{Key: KeyRune, Rune: 'c', Mod: ModCtrl}
	s, ef := Update(st(), c, t0)
	if ef.Quit || !s.QuitAt.After(t0) {
		t.Fatal("first ctrl+c must arm")
	}
	if _, ef = Update(s, c, t0.Add(time.Second)); !ef.Quit {
		t.Fatal("second within 2s must quit")
	}
	if _, ef = Update(s, c, t0.Add(3*time.Second)); ef.Quit {
		t.Fatal("after 2s it re-arms instead")
	}
}

func TestCtrlCClearsInput(t *testing.T) {
	s := st()
	s.Input = typeText(Editor{Hist: []string{"h"}, HistPos: 1}, "abc")
	s, ef := Update(s, Event{Key: KeyRune, Rune: 'c', Mod: ModCtrl}, t0)
	if ef.Quit || s.Input.Text() != "" || !s.QuitAt.IsZero() || len(s.Input.Hist) != 1 {
		t.Fatal(s.Input, s.QuitAt)
	}
}

func TestOtherKeyDisarms(t *testing.T) {
	s, _ := Update(st(), Event{Key: KeyRune, Rune: 'c', Mod: ModCtrl}, t0)
	if s, _ = Update(s, Event{Key: KeyRune, Rune: 'x'}, t0); !s.QuitAt.IsZero() {
		t.Fatal("typing must disarm exit")
	}
}

func TestSubmitEchoes(t *testing.T) {
	s := st()
	s.Input = typeText(Editor{}, "hello")
	s, ef := Update(s, key(KeyEnter, 0), t0)
	if ef.Submit != "hello" || len(s.Log) != 1 || s.Log[0].Text != "hello" || s.Input.Text() != "" {
		t.Fatal(ef, s.Log)
	}
}

func TestResize(t *testing.T) {
	if s, _ := Update(st(), Event{Key: KeyResize, W: 100, H: 30}, t0); s.W != 100 || s.H != 30 {
		t.Fatal(s.W, s.H)
	}
}

func TestShortCwd(t *testing.T) {
	cases := [][3]string{
		{`C:\Users\k\app`, `C:\Users\k`, `~\app`},
		{"/home/k", "/home/k", "~"},
		{"/home/kx/app", "/home/k", "/home/kx/app"},
		{"/srv", "", "/srv"},
	}
	for _, c := range cases {
		if got := shortCwd(c[0], c[1]); got != c[2] {
			t.Errorf("%v: %q", c, got)
		}
	}
}

// entries is a transcript of user messages.
func entries(texts ...string) []Entry {
	var es []Entry
	for _, t := range texts {
		es = append(es, Entry{Kind: EntryUser, Text: t})
	}
	return es
}
