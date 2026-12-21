package main

import (
	"clicoder/internal/config"
	"clicoder/internal/harness"
	"clicoder/internal/llm"
	"clicoder/internal/tui"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
)

// mainTUI runs `clicoder --tui`. Ctrl+C reaches the UI as a key; a signal that would end the
// process (closing the window, kill) quits the UI instead, so the terminal is restored. The UI
// handles os.Interrupt (Ctrl+Break) itself, because one typed in /editor's editor must not quit it.
func mainTUI(sc subCmd, cfg config.Config) {
	if msg := tuiConflict(sc, cfg); msg != "" {
		fmt.Fprintln(os.Stderr, "clicoder:", msg)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	err := runTUI(ctx, cfg, newRouter(cfg.File))
	if errors.Is(err, tui.ErrNotTerminal) {
		fmt.Fprintln(os.Stderr, "clicoder: --tui needs a terminal")
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "clicoder:", err)
		os.Exit(1)
	}
}

// wantTUI: --tui insists; otherwise the UI opens in a terminal unless --repl or a choice it cannot
// take yet (resume, fork, --resume, --trust-hooks) asks for the line REPL.
func wantTUI(sc subCmd, cfg config.Config, isTerm bool) bool {
	return cfg.TUI || !cfg.REPL && isTerm && tuiConflict(sc, cfg) == ""
}

// tuiConflict is why --tui cannot run with the other choices made, or "" when it can.
func tuiConflict(sc subCmd, cfg config.Config) string {
	if sc.Name != "" || cfg.Resume != "" || cfg.TrustHooks {
		return "--tui cannot be combined with resume, fork, --resume or --trust-hooks yet"
	}
	return ""
}

// runTUI shows the full-screen UI, its turns run on r.
func runTUI(ctx context.Context, cfg config.Config, r *llm.Router) error {
	o, err := tuiOptions(cfg, r.Extra)
	if err != nil {
		return err
	}
	b := &tuiBackend{cfg: cfg, p: r, extra: r.Extra, http: r.HTTP}
	o.Backend, o.Providers = b, b
	return errors.Join(tui.Run(ctx, o), b.close())
}

// tuiOptions is what the UI shows: the model (flag, else config.json, else harness.json), its provider, the
// models /models offers, cwd, version.
func tuiOptions(cfg config.Config, extra map[string]llm.Endpoint) (tui.Options, error) {
	h, err := harness.Load(cfg.Home, cfg.Root)
	if err != nil {
		return tui.Options{}, err
	}
	cwd, err := filepath.Abs(cfg.Root)
	if err != nil {
		return tui.Options{}, err
	}
	m := cmp.Or(cfg.Model, h.Settings.Model)
	return tui.Options{
		Model: m, Provider: llm.ProviderName(m), Cwd: cwd, Version: version, Home: cfg.Home, Getenv: os.Getenv,
		Yes: cfg.Yes, Models: llm.Choices(extra, os.Getenv), Recent: cfg.File.Recent,
		Mouse: cfg.File.Mouse == nil || *cfg.File.Mouse,
	}, nil
}
