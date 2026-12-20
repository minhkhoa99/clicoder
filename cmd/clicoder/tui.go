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
)

// mainTUI runs `clicoder --tui`. Ctrl+C reaches the UI as a key, so no signal handling here.
func mainTUI(cfg config.Config) {
	err := runTUI(context.Background(), cfg)
	if errors.Is(err, tui.ErrNotTerminal) {
		fmt.Fprintln(os.Stderr, "clicoder: --tui needs a terminal")
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "clicoder:", err)
		os.Exit(1)
	}
}

// runTUI shows the full-screen UI.
func runTUI(ctx context.Context, cfg config.Config) error {
	o, err := tuiOptions(cfg)
	if err != nil {
		return err
	}
	return tui.Run(ctx, o)
}

// tuiOptions is what the UI shows: the model (flag, else harness.json), its provider, cwd, version.
func tuiOptions(cfg config.Config) (tui.Options, error) {
	h, err := harness.Load(cfg.Home, cfg.Root)
	if err != nil {
		return tui.Options{}, err
	}
	m := cmp.Or(cfg.Model, h.Settings.Model)
	return tui.Options{
		Model: m, Provider: llm.ProviderName(m), Cwd: cfg.Root, Version: version, Home: cfg.Home, Getenv: os.Getenv,
	}, nil
}
