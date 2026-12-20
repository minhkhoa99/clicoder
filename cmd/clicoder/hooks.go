package main

import (
	"clicoder/internal/config"
	"clicoder/internal/hook"
	"clicoder/internal/session"
	"clicoder/internal/tool"
	"errors"
	"fmt"
	"io"
	"time"
)

// hooks trusts the project hooks when asked, loads hooks.json files and registers them.
func hooks(cfg config.Config, out io.Writer) (*hook.Bus, error) {
	if cfg.TrustHooks {
		if err := hook.Trust(cfg.Home, cfg.Root); err != nil {
			return nil, err
		}
	}
	specs, warns, err := hook.Load(cfg.Home, cfg.Root)
	if err != nil {
		return nil, err
	}
	for _, w := range warns {
		fmt.Fprintln(out, "warning: "+w)
	}
	bus := &hook.Bus{}
	r := hook.Runner{Exec: tool.Exec, Dir: cfg.Root, Warn: func(s string) { fmt.Fprintln(out, "warning: "+s) }}
	r.Register(bus, specs)
	return bus, nil
}

// childOpener creates a new session log for each subagent and logs its start.
func childOpener(cfg config.Config) func(session.Start) (*session.Writer, string, error) {
	return func(st session.Start) (*session.Writer, string, error) {
		id := session.NewID()
		w, err := session.Open(sessionDir(cfg), id)
		if err != nil {
			return nil, "", err
		}
		err = errors.Join(w.Append(session.Event{Kind: session.KindStart, At: time.Now().UTC(), Start: &st}), w.Flush())
		if err != nil {
			return nil, "", errors.Join(err, w.Close())
		}
		return w, id, nil
	}
}
