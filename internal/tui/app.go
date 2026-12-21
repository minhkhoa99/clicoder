package tui

import (
	"clicoder/internal/model"
	"os"
	"slices"
	"strings"
	"time"
)

// quitWindow is how long the first Ctrl+C on an empty input keeps exit armed.
const quitWindow = 2 * time.Second

// Update applies one event to the state.
func Update(s State, ev Event, now time.Time) (State, Effect) {
	s, ef := update(s, ev, now)
	return noted(s, now), ef
}

func update(s State, ev Event, now time.Time) (State, Effect) {
	switch {
	case ev.Key == KeyResize:
		s.W, s.H = ev.W, ev.H
		return s, Effect{}
	case ev.Key == KeyWheelUp || ev.Key == KeyWheelDown || ev.Key == KeyClick:
		return mouseKey(s, ev), Effect{}
	case s.Ask != nil:
		return askKey(s, ev, now)
	case s.Confirm != nil && ev.Key == KeyRune && ev.Rune == 'c' && ev.Mod == ModCtrl:
		s.Confirm = nil
		return s, Effect{}
	case s.Confirm != nil:
		return confirmKey(s, ev)
	case ev.Key == KeyRune && ev.Rune == 'c' && ev.Mod == ModCtrl:
		return ctrlCKey(s, now)
	}
	s.QuitAt, s.Notice, s.NoticeAt = time.Time{}, "", time.Time{}
	if s, ef, ok := dialogKey(s, ev); ok {
		return s, ef
	}
	switch {
	case ev.Key == KeyRune && ev.Rune == 'p' && ev.Mod == ModCtrl:
		s.Pop = Popup{Kind: PopPalette, Items: s.Commands}
		return s, Effect{}
	case ev.Key == KeyRune && ev.Rune == 'o' && ev.Mod == ModCtrl:
		return ctrlO(s), Effect{}
	case ev.Key == KeyTab && ev.Mod == ModShift:
		s.Mode = nextMode(s.Mode, s.BypassOK)
		return s, Effect{}
	case ev.Key == KeyTab:
		return s, Effect{} // no second agent to switch to
	}
	if s2, ef, ok := chatKey(s, ev); ok {
		return s2, ef
	}
	before := s.Input.Text()
	in, act := s.Input.Apply(ev)
	s.Input = in
	if act == ActSubmit {
		s.Pop = Popup{}
		return submit(s)
	}
	if (ev.Key == KeyUp || ev.Key == KeyDown) && in.Text() != before {
		s.Pop, s.PopOff = Popup{}, true // a recalled "/entry" must not take ↑↓ from history browsing
		return s, Effect{}
	}
	return syncPopup(s, before)
}

// dialogKey gives the key to what is open over the input: help, the /connect dialog, a popup.
func dialogKey(s State, ev Event) (State, Effect, bool) {
	switch {
	case s.Help:
		s.Help = ev.Key != KeyEsc && ev.Key != KeyEnter
		return s, Effect{}, true
	case s.Connect != nil:
		if s, ef, ok := connectKey(s, ev); ok {
			return s, ef, true
		}
	}
	if s.Pop.Kind != PopNone {
		return popupKey(s, ev)
	}
	return s, Effect{}, false
}

// submit runs "/command args", or sends the input: to the Backend, or only echoed without one.
func submit(s State) (State, Effect) {
	text := s.Input.Text()
	it, args, unknown := slashCommand(text, s.Commands)
	switch {
	case unknown:
		s.Notice = "unknown command " + strings.Fields(text)[0]
		return s, Effect{}
	case s.Busy && (it.Name == "" || startsTurn(it)):
		s.Notice = busyNotice // one turn at a time; the input waits
		return s, Effect{}
	case it.Name == "" && strings.HasPrefix(text, "!"):
		return bang(s, text)
	case it.Name != "":
		if it.Kind == ItemCustom || it.Phase == 0 && args == "" {
			s.Input = setInput(s.Input, "") // otherwise keep text the command would drop
		}
		return runCommand(s, it, args)
	}
	s.Log = append(slices.Clip(s.Log), Entry{Kind: EntryUser, Text: text, Mode: s.Mode})
	s.Input = s.Input.Sent()
	s.Busy, s.Follow, s.NewBelow = s.HasAI, true, false
	return s, Effect{Submit: text, Turn: turnText(s, text)}
}

// nextMode cycles ask → auto-edit → plan, then bypass when --yes allowed it, then ask.
func nextMode(m model.PermMode, bypassOK bool) model.PermMode {
	switch m {
	case model.PermAsk:
		return model.PermAutoEdit
	case model.PermAutoEdit:
		return model.PermPlan
	case model.PermPlan:
		if bypassOK {
			return model.PermBypass
		}
	}
	return model.PermAsk
}

// setInput replaces the input text, cursor at the end, leaving history browsing.
func setInput(e Editor, text string) Editor {
	return Editor{Buf: []rune(text), Cur: len([]rune(text)), Hist: e.Hist, HistPos: len(e.Hist)}
}

// ctrlCKey closes a dialog over the input, or else acts on the input as ctrlC does.
func ctrlCKey(s State, now time.Time) (State, Effect) {
	s.Notice, s.NoticeAt = "", time.Time{}
	if s.Connect != nil {
		return cancelConnect(s)
	}
	if s.Help || s.Pop.dialog() || s.Pop.Kind == PopAgents {
		s.Help, s.Pop = false, Popup{} // the input under the dialog stays
		return s, Effect{}
	}
	before := s.Input.Text()
	s, ef := ctrlC(s, now)
	s, _ = syncPopup(s, before)
	return s, ef
}

// ctrlC clears a non-empty input; on an empty one the first press arms exit, the second exits.
func ctrlC(s State, now time.Time) (State, Effect) {
	switch {
	case len(s.Input.Buf) > 0:
		s.Input = setInput(s.Input, "")
		s.QuitAt = time.Time{}
	case s.Busy:
		return s, Effect{Cancel: true}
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

// bang runs "!cmd" through the Backend; it shows as a Bash block. A turn must not be running.
func bang(s State, text string) (State, Effect) {
	cmd := strings.TrimSpace(text[1:])
	if cmd == "" {
		s.Notice = "type a command after !"
		return s, Effect{}
	}
	s.Input = s.Input.Sent()
	if !s.HasAI {
		s.Log = append(slices.Clip(s.Log), Entry{Kind: EntryErr, Text: "! needs the AI backend"})
		return s, Effect{Submit: text}
	}
	s.Busy, s.Follow, s.NewBelow = true, true, false
	return s, Effect{Submit: text, Shell: cmd}
}
