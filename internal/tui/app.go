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
	case ev.Key == KeyRune && ev.Rune == 'c' && ev.Mod == ModCtrl:
		return ctrlCKey(s, now)
	}
	s.QuitAt, s.Notice, s.NoticeAt = time.Time{}, "", time.Time{}
	if s.Help {
		s.Help = ev.Key != KeyEsc && ev.Key != KeyEnter
		return s, Effect{}
	}
	if s.Pop.Kind != PopNone {
		if s, ef, ok := popupKey(s, ev); ok {
			return s, ef
		}
	}
	switch {
	case ev.Key == KeyRune && ev.Rune == 'p' && ev.Mod == ModCtrl:
		s.Pop = Popup{Kind: PopPalette, Items: s.Commands}
		return s, Effect{}
	case ev.Key == KeyTab && ev.Mod == ModShift:
		s.Mode = nextMode(s.Mode, s.BypassOK)
		return s, Effect{}
	case ev.Key == KeyTab:
		return s, Effect{} // no second agent to switch to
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

// submit runs "/command args", or sends the input. Phase 2: a sent message is only echoed.
func submit(s State) (State, Effect) {
	text := s.Input.Text()
	it, args, unknown := slashCommand(text, s.Commands)
	switch {
	case unknown:
		s.Notice = "unknown command " + strings.Fields(text)[0]
		return s, Effect{}
	case it.Name != "":
		if it.Kind == ItemCustom || it.Phase == 0 && args == "" {
			s.Input = setInput(s.Input, "") // otherwise keep text the command would drop
		}
		return runCommand(s, it, args)
	}
	s.Msgs = append(slices.Clip(s.Msgs), text)
	s.Input = s.Input.Sent()
	return s, Effect{Submit: text}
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
	if s.Help || s.Pop.Kind == PopPalette || s.Pop.Kind == PopAgents {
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
