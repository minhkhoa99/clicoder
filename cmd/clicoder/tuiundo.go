package main

import (
	"clicoder/internal/agent"
	"clicoder/internal/session"
	"clicoder/internal/tool"
	"clicoder/internal/tui"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"
)

// Undo rewinds the last turn still in the history: its files go back, its messages leave what the model sees,
// and its text goes back to the input box. Without force, files changed since, files not kept and shell
// commands are put to the user first, and nothing changes.
func (b *tuiBackend) Undo(_ context.Context, force bool, emit func(tui.AgentEvent)) tui.TurnEnd {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.a == nil {
		return tui.TurnEnd{Status: b.status(), Note: session.ErrNothingToUndo.Error()}
	}
	evs, err := session.Read(b.logPath(b.a.SessionID))
	if err != nil {
		return b.end(agent.TurnResult{}, err)
	}
	u, err := session.PlanUndo(evs, func(id string) ([]session.Event, error) { return session.Read(b.logPath(id)) })
	switch {
	case errors.Is(err, session.ErrNothingToUndo) || errors.Is(err, session.ErrPastCompaction):
		return tui.TurnEnd{Status: b.status(), Note: err.Error()}
	case err != nil:
		return b.end(agent.TurnResult{}, err)
	}
	if warn := b.undoWarnings(u); len(warn) > 0 && !force {
		emit(tui.AgentEvent{Kind: tui.AgentUndoAsk, List: warn})
		return tui.TurnEnd{Status: b.status()}
	}
	paths, rerr := restoreAll(b.cfg.Root, u)
	rewind := &session.Rewind{Turn: u.Turn, Paths: paths}
	rw := session.Event{Kind: session.KindRewind, At: time.Now().UTC(), Rewind: rewind}
	if err := errors.Join(b.a.Log.Append(rw), b.a.Log.Flush()); err != nil {
		return b.end(agent.TurnResult{}, errors.Join(rerr, err))
	}
	evs = append(evs, rw)
	b.a.History, b.a.Used = session.Derive(evs), session.LastInput(evs)
	emit(tui.AgentEvent{Kind: tui.AgentUndone, Text: b.popTurn(u.Text)})
	end := tui.TurnEnd{Status: b.status(), Note: fmt.Sprintf("undid the last turn: %d file(s) restored", len(paths))}
	if rerr != nil {
		end.Note, end.Err = end.Note+"\nerror: "+rerr.Error(), true
	}
	return end
}

// logPath is a session log of this project; a child id comes from the log, so it must be a bare name.
func (b *tuiBackend) logPath(id string) string {
	return filepath.Join(sessionDir(b.cfg), filepath.Base(id)+".jsonl")
}

// undoWarnings is what the user should know before an undo: files changed since the turn, files it cannot
// restore, and shell commands it cannot undo.
func (b *tuiBackend) undoWarnings(u session.Undo) []string {
	var warn []string
	for _, f := range u.Files {
		switch {
		case f.Before.Skipped:
			warn = append(warn, "cannot restore (over 1 MiB): "+b.rel(f.Before.Path))
		case tool.Changed(f.Before, f.Since):
			warn = append(warn, "changed since: "+b.rel(f.Before.Path))
		}
	}
	if u.Shell {
		warn = append(warn, "shell commands of this turn are not undone")
	}
	if u.Lost {
		warn = append(warn, "a subagent's log is missing: its file changes are not undone")
	}
	return warn
}

// rel is path relative to the project, "/"-separated, for display.
func (b *tuiBackend) rel(path string) string {
	root, err := filepath.Abs(b.cfg.Root)
	if r, rerr := filepath.Rel(root, path); err == nil && rerr == nil {
		return filepath.ToSlash(r)
	}
	return path
}

// restoreAll puts back every file u kept, and names the ones it restored.
func restoreAll(root string, u session.Undo) ([]string, error) {
	var paths []string
	var errs []error
	for _, f := range slices.Backward(u.Files) { // the earliest state is written last: one file may have two spellings
		if err := tool.Restore(root, f.Before); err != nil {
			errs = append(errs, err)
			continue
		}
		paths = append(paths, f.Before.Path)
	}
	return paths, errors.Join(errs...)
}

// popTurn forgets the undone turn and gives its typed text; logged is the fallback when it was not sent here.
// The mode note follows the turns left: the model no longer sees the undone turn's.
func (b *tuiBackend) popTurn(logged string) string {
	b.turns = max(b.turns-1, 0)
	if len(b.sent) == 0 {
		return logged
	}
	last := b.sent[len(b.sent)-1]
	b.sent = b.sent[:len(b.sent)-1]
	b.ran = append(last.ran, b.ran...) // its "!" output goes with the next message again
	b.last = 0
	if len(b.sent) > 0 {
		b.last = b.sent[len(b.sent)-1].mode
	}
	return last.text
}
