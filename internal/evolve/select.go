package evolve

import (
	"clicoder/internal/session"
	"clicoder/internal/tool"
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// selectSessions reads --session, or the newest --last top-level sessions, newest first.
func selectSessions(o Options) ([]sessionLog, error) {
	dir := filepath.Join(o.Root, ".clicoder", "sessions")
	if o.Session != "" {
		if o.Session != filepath.Base(o.Session) || strings.ContainsAny(o.Session, `/\`) {
			return nil, fmt.Errorf("session %q: %w", o.Session, ErrNotReplayable)
		}
		evs, err := session.Read(filepath.Join(dir, o.Session+".jsonl"))
		if err != nil {
			return nil, fmt.Errorf("session %s: %w", o.Session, err)
		}
		return []sessionLog{{ID: o.Session, Events: evs}}, nil
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "*.jsonl")) // the pattern is valid
	var logs []sessionLog
	for _, p := range paths {
		evs, err := session.Read(p)
		if err != nil || len(evs) == 0 || evs[0].Start == nil || evs[0].Start.Parent != "" || !hasTurn(evs) {
			continue // unreadable, a subagent's log, or left before any task
		}
		logs = append(logs, sessionLog{ID: strings.TrimSuffix(filepath.Base(p), ".jsonl"), Events: evs})
	}
	slices.SortFunc(logs, func(a, b sessionLog) int { return b.Events[0].At.Compare(a.Events[0].At) })
	if len(logs) == 0 {
		return nil, fmt.Errorf("%w: no sessions in %s", ErrNotReplayable, dir)
	}
	return logs[:min(len(logs), o.Last)], nil
}

// replayable picks the newest session whose first task can run again on its own code.
func replayable(ctx context.Context, root string, logs []sessionLog) (baseline, error) {
	for _, l := range logs {
		b, ok := baselineOf(l.Events)
		if ok && tool.HasCommit(ctx, root, b.Git.Head) {
			return b, nil
		}
	}
	return baseline{}, fmt.Errorf("%w: the chosen sessions have no finished first turn with code state to replay "+
		"(started before evolve existed, first turn cancelled or failed, a diff over 1 MiB, or a commit no longer "+
		"in the repo)", ErrNotReplayable)
}

// baselineOf reads a session's code state, first task and how it ended. Pure.
func baselineOf(evs []session.Event) (baseline, bool) {
	var b baseline
	found := false
	for _, e := range evs {
		switch {
		case e.Kind == session.KindStart && e.Start != nil && b.Model == "":
			b.Model, b.Effort = e.Start.Model, e.Start.Effort
		case e.Kind == session.KindGit && e.Git != nil && !found:
			b.Git, found = *e.Git, !e.Git.TooLarge
		}
	}
	task, st, ok := FirstTurn(evs)
	b.Task, b.Stats = task, st
	// a cancelled or failed first turn is no fair baseline: nothing finished could beat it
	return b, found && ok && b.Stats.Status == "done" && cmp.Or(b.Git.Head, "") != ""
}

func hasTurn(evs []session.Event) bool {
	return slices.ContainsFunc(evs, func(e session.Event) bool { return e.Kind == session.KindTurnEnd })
}
