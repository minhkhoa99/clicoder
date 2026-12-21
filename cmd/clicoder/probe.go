package main

import (
	"clicoder/internal/agent"
	"clicoder/internal/budget"
	"clicoder/internal/config"
	"clicoder/internal/evolve"
	"clicoder/internal/harness"
	"clicoder/internal/hook"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"clicoder/internal/tool"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"time"
)

// probeRun returns the runner evolve calls per candidate: one unattended turn in the
// worktree, with the same wiring as a session there. It returns the session log's path.
func probeRun(home string, out io.Writer) func(context.Context, evolve.ProbeSpec) (string, error) {
	return func(ctx context.Context, ps evolve.ProbeSpec) (string, error) {
		cfg := config.Config{Root: ps.Root, Home: home, Model: ps.Model, Effort: ps.Effort}
		h, err := harness.Load(home, ps.Root)
		if err != nil {
			return "", err
		}
		s, err := pin(ps.Root, h, nil, io.Discard)
		if err != nil {
			return "", err
		}
		s.TaskBudget = 0 // the baseline ran without a cap the probe could hit first
		bus, err := probeHooks(home, ps, out)
		if err != nil {
			return "", err
		}
		id := session.NewID()
		w, hist, err := openSession(cfg, nil, s, id)
		if err != nil {
			return "", err
		}
		user, err := harness.LoadUser(home)
		if err != nil {
			return "", err
		}
		a := probeAgent(cfg, h, s, ps)
		// test patterns run unasked in a probe, so only the user's own layers may add them
		a.Cfg.Allow = append(slices.Clone(h.Settings.Allow), user.Settings.Test...)
		a.Log, a.History, a.Hooks, a.SessionID, a.Sink = w, hist, bus, id, probeSink{Out: out}
		if s.Task != nil {
			s.Task.Parent, s.Task.Open = a, childOpener(cfg)
		}
		_, err = a.Turn(ctx, ps.Task)
		return filepath.Join(sessionDir(cfg), id+".jsonl"), errors.Join(err, w.Close())
	}
}

// probeAgent is a session agent that never asks: what the policy allows runs, the rest is denied.
func probeAgent(cfg config.Config, h harness.Harness, s setup, ps evolve.ProbeSpec) *agent.Agent {
	return &agent.Agent{
		Cfg: agent.Config{
			Model: cfg.Model, Effort: cfg.Effort, Allow: h.Settings.Allow, Deny: h.Settings.Deny,
			Window: budget.Window(cfg.Model, h.Settings.ContextWindow), Test: h.Settings.Test,
		},
		Provider: ps.Provider, Tools: s.Tools, Approver: noAsk{}, Prefix: s.Prefix, HarnessHash: s.Hash,
		Env: func() string { return harness.Env(cfg.Root, time.Now()) }, Cwd: cfg.Root,
	}
}

// probeHooks loads hooks as a session in the user's project would (project hooks only
// when trusted there), running them in the worktree.
func probeHooks(home string, ps evolve.ProbeSpec, out io.Writer) (*hook.Bus, error) {
	specs, _, err := hook.Load(home, ps.MainRoot)
	if err != nil {
		return nil, err
	}
	bus := &hook.Bus{}
	r := hook.Runner{Exec: tool.Exec, Dir: ps.Root, Warn: func(s string) { fmt.Fprintln(out, "warning: "+s) }}
	r.Register(bus, specs)
	return bus, nil
}

// Approve denies: nobody is there to answer.
func (noAsk) Approve(context.Context, string, json.RawMessage) (model.Approval, error) {
	return model.Approval{}, nil
}

// OnText hides the probe's replies; only the comparison matters.
func (probeSink) OnText(string) {}

// OnTool prints one line per tool call.
func (p probeSink) OnTool(_, name string, _ json.RawMessage) {
	fmt.Fprintf(p.Out, "  probe › %s\n", name)
}

// OnToolEnd shows nothing: one line per call is enough.
func (probeSink) OnToolEnd(string, string, bool) {}
