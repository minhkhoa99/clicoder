package tui

import (
	"os"
	"slices"
	"strings"
	"time"
)

// quitWindow is how long the first Ctrl+C on an empty input keeps exit armed.
const quitWindow = 2 * time.Second

// Update applies one event to the state. Phase 1: a sent message is only echoed.
func Update(s State, ev Event, now time.Time) (State, Effect) {
	switch {
	case ev.Key == KeyResize:
		s.W, s.H = ev.W, ev.H
		return s, Effect{}
	case ev.Key == KeyRune && ev.Rune == 'c' && ev.Mod == ModCtrl:
		return ctrlC(s, now)
	}
	s.QuitAt = time.Time{}
	in, act := s.Input.Apply(ev)
	s.Input = in
	if act != ActSubmit {
		return s, Effect{}
	}
	text := in.Text()
	s.Msgs = append(slices.Clip(s.Msgs), text)
	s.Input = in.Sent()
	return s, Effect{Submit: text}
}

// ctrlC clears a non-empty input; on an empty one the first press arms exit, the second exits.
func ctrlC(s State, now time.Time) (State, Effect) {
	switch {
	case len(s.Input.Buf) > 0:
		s.Input = Editor{Hist: s.Input.Hist, HistPos: len(s.Input.Hist)}
		s.QuitAt = time.Time{}
	case now.Before(s.QuitAt):
		return s, Effect{Quit: true}
	default:
		s.QuitAt = now.Add(quitWindow)
	}
	return s, Effect{}
}

// shortCwd shows a cwd inside home as "~…".
func shortCwd(cwd, home string) string {
	if home == "" || !strings.HasPrefix(cwd, home) {
		return cwd
	}
	rest := cwd[len(home):]
	if rest != "" && rest[0] != '/' && rest[0] != os.PathSeparator && rest[0] != '\\' {
		return cwd
	}
	return "~" + rest
}
