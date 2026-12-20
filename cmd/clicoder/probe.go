package main

import (
	"clicoder/internal/agent"
	"clicoder/internal/budget"
	"clicoder/internal/config"
	"clicoder/internal/evolve"
	"clicoder/internal/harness"
	"clicoder/internal/hook"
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
		a := probeAgent(cfg, h, s, ps)
		a.Log, a.History, a.Hooks, a.SessionID, a.Sink = w, hist, bus, id, probeSink{Out: out}
		if s.Task != nil {
			s.Task.Parent, s.Task.Open = a, childOpener(cfg)
		}
		_, err = a.Turn(ctx, ps.Task)
		return filepath.Join(sessionDir(cfg), id+".jsonl"), errors.Join(err, w.Close())
	}
}

// probeAgent is a session agent that never asks: allow and test patterns run, the rest is denied.
func probeAgent(cfg config.Config, h harness.Harness, s setup, ps evolve.ProbeSpec) *agent.Agent {
	allow := append(slices.Clone(h.Settings.Allow), h.Settings.Test...)
	return &agent.Agent{
		Cfg: agent.Config{
			Model: cfg.Model, Effort: cfg.Effort, Allow: allow, Deny: h.Settings.Deny,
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
func (noAsk) Approve(context.Context, string, json.RawMessage) (bool, error) { return false, nil }

// OnText hides the probe's replies; only the comparison matters.
func (probeSink) OnText(string) {}

// OnTool prints one line per tool call.
func (p probeSink) OnTool(name string, _ json.RawMessage) {
	fmt.Fprintf(p.Out, "  probe › %s\n", name)
}
