package main

import (
	"clicoder/internal/agent"
	"clicoder/internal/budget"
	"clicoder/internal/config"
	"clicoder/internal/harness"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"clicoder/internal/tool"
	"clicoder/internal/ui"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

// run wires one session and drives the REPL until EOF or Ctrl+C at the prompt.
func run(ctx context.Context, cfg config.Config, pr *ui.Prompter, p agent.Provider) error {
	a, w, err := build(cfg, wiring{Out: pr.Out, Approver: pr, Sink: ui.Printer{Out: pr.Out}}, p)
	if err != nil {
		return err
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)
	r := replState{agent: a, term: pr, cfg: cfg, sig: sig}
	r.needGit = cfg.Resume == "" // a resumed session keeps the code state it started on
	r.cfg.Model, r.cfg.Effort = a.Cfg.Model, a.Cfg.Effort
	return errors.Join(r.loop(ctx), w.Close())
}

// build loads the harness, opens the session log (new or resumed) and wires the agent to it.
func build(cfg config.Config, wr wiring, p agent.Provider) (*agent.Agent, *session.Writer, error) {
	h, err := harness.Load(cfg.Home, cfg.Root)
	if err != nil {
		return nil, nil, err
	}
	for _, w := range h.Warnings {
		fmt.Fprintln(wr.Out, "warning: "+w)
	}
	cfg.Model, cfg.Effort = cmp.Or(cfg.Model, h.Settings.Model), cmp.Or(cfg.Effort, h.Settings.Effort)
	cfg, evs, err := resumeLog(cfg)
	if err != nil {
		return nil, nil, err
	}
	s, err := pin(cfg.Root, h, evs, wr.Out)
	if err != nil {
		return nil, nil, err
	}
	bus, err := hooks(cfg, wr.Out)
	if err != nil {
		return nil, nil, err
	}
	id := cmp.Or(cfg.Resume, session.NewID())
	w, hist, err := openSession(cfg, evs, s, id)
	if err != nil {
		return nil, nil, err
	}
	a := &agent.Agent{
		Cfg: agent.Config{
			Model: cfg.Model, Effort: cfg.Effort, Allow: h.Settings.Allow, Deny: h.Settings.Deny, Yes: cfg.Yes,
			TaskBudget: s.TaskBudget, Window: budget.Window(cfg.Model, h.Settings.ContextWindow), Test: h.Settings.Test,
		},
		Provider: p, Tools: s.Tools, Approver: wr.Approver, Sink: wr.Sink, Log: w, History: hist,
		Prefix: s.Prefix, HarnessHash: s.Hash, Used: session.LastInput(evs), Series: session.Series(evs),
		Env:   func() string { return harness.Env(cfg.Root, time.Now()) },
		Hooks: bus, SessionID: id, Cwd: cfg.Root,
		Snapshot: func(name string, in json.RawMessage) (model.FileBefore, bool) {
			return tool.Snapshot(cfg.Root, name, in)
		},
	}
	if s.Task != nil {
		s.Task.Parent, s.Task.Open = a, childOpener(cfg)
	}
	return a, w, nil
}

// resumeLog reads --resume's log and adopts the session's model and effort.
func resumeLog(cfg config.Config) (config.Config, []session.Event, error) {
	id := cfg.Resume
	if id == "" {
		return cfg, nil, nil
	}
	if id != filepath.Base(id) || strings.ContainsAny(id, `/\`) {
		return cfg, nil, fmt.Errorf("resume %q: %w", id, errBadSessionID)
	}
	evs, err := session.Read(filepath.Join(sessionDir(cfg), id+".jsonl"))
	if err != nil {
		return cfg, nil, fmt.Errorf("resume %s: %w", id, err)
	}
	cfg, err = sessionSettings(cfg, evs)
	return cfg, evs, err
}

// sessionSettings keeps model and effort from the session's last Start: changing them
// mid-session invalidates the prompt cache and replayed thinking. Pure.
func sessionSettings(cfg config.Config, evs []session.Event) (config.Config, error) {
	var start *session.Start
	for _, e := range evs {
		if e.Kind == session.KindStart && e.Start != nil {
			start = e.Start
		}
	}
	if start == nil {
		return cfg, nil
	}
	if cfg.Explicit["model"] && cfg.Model != start.Model || cfg.Explicit["effort"] && cfg.Effort != start.Effort {
		return cfg, fmt.Errorf("session uses %s (effort %s): %w", start.Model, start.Effort, errSessionSetting)
	}
	cfg.Model, cfg.Effort = start.Model, start.Effort
	return cfg, nil
}

// openSession opens the log and rebuilds history from evs (nil for a new session).
func openSession(cfg config.Config, evs []session.Event, s setup, id string) (*session.Writer, []model.Message, error) {
	hist, logged := session.Derive(evs), session.LoggedCount(evs)
	w, err := session.Open(sessionDir(cfg), id)
	if err != nil {
		return nil, nil, err
	}
	start := session.Start{
		Model: cfg.Model, Effort: cfg.Effort, HarnessHash: s.Hash, Cwd: cfg.Root, Prefix: &s.Prefix, TaskBudget: s.TaskBudget,
	}
	err = w.Append(session.Event{Kind: session.KindStart, At: time.Now().UTC(), Start: &start})
	if err == nil && len(hist) > logged {
		// Derive synthesized a closing message after a crash: log it before sending.
		kind := session.KindToolResults
		if hist[len(hist)-1].Role == model.RoleAssistant {
			kind = session.KindAssistant
		}
		err = w.Append(session.Event{Kind: kind, At: time.Now().UTC(), Msg: &hist[len(hist)-1]})
	}
	if err = errors.Join(err, w.Flush()); err != nil {
		return nil, nil, errors.Join(err, w.Close())
	}
	return w, hist, nil
}

func sessionDir(cfg config.Config) string { return filepath.Join(cfg.Root, ".clicoder", "sessions") }
