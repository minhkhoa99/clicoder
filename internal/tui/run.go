package tui

import (
	"clicoder/internal/model"
	"cmp"
	"context"
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	enterAlt = "\x1b[?1049h"
	leaveAlt = "\x1b[0m\x1b[?25h\x1b[?1049l"
)

// Run shows the full-screen UI until the user quits. ErrNotTerminal when stdin or stdout is not one.
func Run(ctx context.Context, o Options) error {
	c, err := openConsole(o.Mouse)
	if err != nil {
		return err
	}
	// Ctrl+C is a key in raw mode; an interrupt signal is Ctrl+Break or kill -INT, or one meant for /editor.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)
	o.interrupts = sig
	return run(ctx, c, o, time.Now)
}

// run drives c. The terminal is restored on every way out, a panic included.
func run(ctx context.Context, c console, o Options, clock func() time.Time) (err error) {
	defer func() {
		r := recover()
		_, werr := c.Write([]byte(leaveExtra + leaveAlt))
		if e := errors.Join(werr, c.Restore()); e != nil {
			err = errors.Join(err, e)
		}
		if r != nil {
			panic(r)
		}
	}()
	if _, err := c.Write([]byte(enterSeq(o.Mouse))); err != nil {
		return err
	}
	if o.Getenv == nil {
		o.Getenv = os.Getenv
	}
	l := &loop{
		c: c, mode: colorMode(runtime.GOOS, o.Getenv), clock: clock, cwd: o.Cwd, edit: o.edit, sig: o.interrupts,
		settle: cmp.Or(o.settle, resizeSettle), backend: o.Backend, agent: make(chan AgentEvent, 64),
		providers: o.Providers,
	}
	if l.edit == nil {
		argv := editorCmd(o.Getenv, runtime.GOOS, isFile)
		l.edit = func(ctx context.Context, text string) (string, error) { return editText(ctx, argv, text) }
	}
	if o.Home != "" {
		l.histPath = filepath.Join(o.Home, ".clicoder", "history.jsonl")
	}
	s, err := l.start(o)
	if err != nil {
		return err
	}
	return l.events(ctx, s)
}

// start paints the first frame, then loads the history so startup never waits on the file.
func (l *loop) start(o Options) (State, error) {
	w, h, err := l.c.Size()
	if err != nil {
		return State{}, err
	}
	s := State{
		W: w, H: h, Agent: "Build", Model: o.Model, Provider: o.Provider, Cwd: shortCwd(o.Cwd, o.Home),
		Version: o.Version, Commands: builtinCommands(), Mode: model.PermAsk, BypassOK: o.Yes,
		HasAI: o.Backend != nil, Follow: true, Models: o.Models, Recent: o.Recent,
	}
	if o.Yes {
		s.Mode = model.PermBypass
	}
	l.paint(s)
	if l.histPath != "" {
		// History is a convenience: an unreadable file means an empty history, not a failed start.
		hist, _ := loadHistory(l.histPath, o.Cwd)
		s.Input = Editor{Hist: hist, HistPos: len(hist)}
	}
	var notes []string
	s.Commands, notes = mergeCommands(s.Commands, loadCommands(o.Cwd, o.Home))
	if len(notes) > 0 {
		s.Notice, s.NoticeAt = strings.Join(notes, "; "), l.clock()
		l.paint(s)
	}
	return s, nil
}

// events applies input and the running turn's events until quit, a read error, or ctx is done.
func (l *loop) events(ctx context.Context, s State) error {
	in := make(chan readResult, 1)
	go l.read(in)
	defer l.finish()
	var expire, settled, text <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-l.sig:
			return nil
		case r := <-in:
			var quit bool
			var err error
			if s, quit, err = l.input(ctx, s, r); quit || err != nil {
				return err
			}
			if onlyResizes(r.evs) {
				settled = time.After(l.settle) // the terminal sends a burst while the user drags
				continue
			}
		case ev := <-l.agent:
			var now bool
			if s, now = l.onAgent(s, ev); !now {
				text = l.textTick(text)
				continue
			}
		case <-text:
			text = nil
		case <-expire:
		case <-settled:
		}
		settled = nil
		l.paint(s)
		expire = l.expiry(s)
	}
}

// input applies one console read; quit when the user quit or the read failed.
func (l *loop) input(ctx context.Context, s State, r readResult) (State, bool, error) {
	if r.panicked != nil {
		panic(r.panicked) // re-raised here so run's deferred restore sees it
	}
	if r.err != nil {
		return s, true, r.err
	}
	s, quit := l.apply(ctx, s, r.evs)
	return s, quit, nil
}

// apply runs Update for each event, carries out its effects and saves sent text to the history file.
func (l *loop) apply(ctx context.Context, s State, evs []Event) (State, bool) {
	for _, ev := range evs {
		var ef Effect
		s, ef = Update(s, ev, l.clock())
		if ev.Key == KeyResize {
			l.prev = nil // the terminal may have cut or reflowed the screen even at the same size
		}
		if ef.Editor {
			s = l.editInput(ctx, s)
		}
		l.runEffects(ctx, ef, s.Mode)
		s = l.providerEffects(ctx, s, ef)
		if ef.NeedFiles {
			s = withFiles(s, listFiles(ctx, l.cwd)) // once per run, bounded by git's 2 s timeout
		}
		if typed := cmp.Or(ef.Typed, ef.Submit); typed != "" && l.histPath != "" {
			// A history write failure must not interrupt typing; the entry is only lost from ↑.
			_ = appendHistory(l.histPath, l.cwd, typed)
		}
		s = noted(s, l.clock()) // a notice the effects set, such as an editor error
		if ef.Quit {
			return s, true
		}
	}
	return s, false
}

// onlyResizes reports whether evs are all resize events.
func onlyResizes(evs []Event) bool {
	for _, ev := range evs {
		if ev.Key != KeyResize {
			return false
		}
	}
	return len(evs) > 0
}

// paint draws s over the last frame.
func (l *loop) paint(s State) {
	f := View(s, l.clock())
	// A failed write means the terminal is gone; the next read reports it.
	_, _ = l.c.Write(Paint(l.prev, f, l.mode))
	l.prev, l.painted = f, time.Now()
}

// expiry fires when the "ctrl+c again" hint or the notice must disappear; nil when nothing will.
func (l *loop) expiry(s State) <-chan time.Time {
	now := l.clock()
	var next time.Time
	consider := func(t time.Time) {
		if t.After(now) && (next.IsZero() || t.Before(next)) {
			next = t
		}
	}
	consider(s.QuitAt)
	if s.Notice != "" && !s.NoticeAt.IsZero() {
		consider(s.NoticeAt.Add(noticeFor))
	}
	if next.IsZero() {
		return nil
	}
	return time.After(next.Sub(now))
}

// read forwards console reads, and a panic, to the loop.
func (l *loop) read(out chan<- readResult) {
	defer func() {
		if r := recover(); r != nil {
			out <- readResult{panicked: r}
		}
	}()
	for {
		evs, err := l.c.Read()
		if err == nil && len(evs) == 0 { // a mouse move on Windows: nothing to apply or paint
			continue
		}
		out <- readResult{evs: evs, err: err}
		if err != nil {
			return
		}
	}
}
