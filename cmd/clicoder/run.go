package main

import (
	"clicoder/internal/agent"
	"clicoder/internal/config"
	"clicoder/internal/harness"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"clicoder/internal/tool"
	"clicoder/internal/ui"
	"context"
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
	a, w, err := build(cfg, pr, p)
	if err != nil {
		return err
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)
	r := replState{agent: a, term: pr, cfg: cfg, sig: sig}
	r.cfg.Model, r.cfg.Effort = a.Cfg.Model, a.Cfg.Effort
	return errors.Join(r.loop(ctx), w.Close())
}

// build opens the session log (new or resumed) and wires the agent to it.
func build(cfg config.Config, pr *ui.Prompter, p agent.Provider) (*agent.Agent, *session.Writer, error) {
	h := harness.Load()
	cfg, evs, err := resumeLog(cfg)
	if err != nil {
		return nil, nil, err
	}
	w, hist, err := openSession(cfg, evs, h.Hash)
	if err != nil {
		return nil, nil, err
	}
	s := tool.NewSet(cfg.Root)
	return &agent.Agent{
		Cfg: agent.Config{
			Model: cfg.Model, Effort: cfg.Effort, Allow: cfg.Allow, Deny: cfg.Deny, Yes: cfg.Yes,
		},
		Provider: p, Tools: []agent.Tool{s.Read, s.Grep, s.Edit, s.Shell},
		Approver: pr, Sink: ui.Printer{Out: pr.Out}, Log: w, Harness: h, History: hist,
	}, w, nil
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
func openSession(cfg config.Config, evs []session.Event, harnessHash string) (*session.Writer, []model.Message, error) {
	id := cfg.Resume
	if id == "" {
		id = session.NewID()
	}
	hist, logged := session.Derive(evs), countMessages(evs)
	w, err := session.Open(sessionDir(cfg), id)
	if err != nil {
		return nil, nil, err
	}
	start := session.Start{Model: cfg.Model, Effort: cfg.Effort, HarnessHash: harnessHash, Cwd: cfg.Root}
	err = w.Append(session.Event{Kind: session.KindStart, At: time.Now().UTC(), Start: &start})
	if err == nil && len(hist) > logged {
		// Derive synthesized results for an unanswered tool_use: log them before sending.
		err = w.Append(session.Event{Kind: session.KindToolResults, At: time.Now().UTC(), Msg: &hist[len(hist)-1]})
	}
	if err = errors.Join(err, w.Flush()); err != nil {
		return nil, nil, errors.Join(err, w.Close())
	}
	return w, hist, nil
}

func sessionDir(cfg config.Config) string { return filepath.Join(cfg.Root, ".clicoder", "sessions") }

func countMessages(evs []session.Event) int {
	n := 0
	for _, e := range evs {
		if e.Msg != nil && (e.Kind == session.KindUser || e.Kind == session.KindAssistant ||
			e.Kind == session.KindToolResults) {
			n++
		}
	}
	return n
}
