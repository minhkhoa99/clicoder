package main

import (
	"clicoder/internal/agent"
	"clicoder/internal/config"
	"clicoder/internal/evolve"
	"clicoder/internal/ui"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

// runEvolve runs `clicoder evolve`, or restores a harness with --rollback.
func runEvolve(ctx context.Context, ec config.Evolve, pr *ui.Prompter, p agent.Provider) error {
	o := evolve.Options{
		Root: ec.Root, Home: ec.Home, Session: ec.Session, Last: ec.Last, K: ec.K, Budget: ec.Budget,
		Yes: ec.Yes, Global: ec.Global,
	}
	if ec.Rollback != "" {
		return evolve.Rollback(o, ec.Rollback, pr.Out)
	}
	d := evolve.Deps{Provider: p, Probe: probeRun(ec.Home, pr.Out), Out: pr.Out, Confirm: confirm(ctx, pr)}
	return evolve.Run(ctx, o, d)
}

// confirm asks a yes/no question on the terminal; anything but y or yes is no.
func confirm(ctx context.Context, pr *ui.Prompter) func(string) (bool, error) {
	return func(q string) (bool, error) {
		fmt.Fprint(pr.Out, q)
		line, err := pr.ReadLine(ctx)
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		a := strings.ToLower(strings.TrimSpace(line))
		return a == "y" || a == "yes", err
	}
}
