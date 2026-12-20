// Command clicoder is a lightweight coding agent for the terminal.
package main

import (
	"bufio"
	"clicoder/internal/config"
	"clicoder/internal/tui"
	"clicoder/internal/ui"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
)

// version is set from the release tag: -ldflags "-X main.version=v1.2.3".
var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "evolve" {
		mainEvolve()
		return
	}
	sc, args := subcommand(os.Args[1:])
	cfg, err := config.Load(args, os.Getenv)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if wantTUI(sc, cfg, tui.IsTerminal()) {
		mainTUI(sc, cfg)
		return
	}
	term := &ui.Prompter{In: bufio.NewReader(os.Stdin), Out: os.Stdout}
	if sc.Name != "" {
		cfg.Resume, err = pickSession(context.Background(), sc, sessionDir(cfg), term)
		if err != nil {
			fmt.Fprintf(os.Stderr, "clicoder %s: %v\n", sc.Name, err)
			os.Exit(1)
		}
		if cfg.Resume == "" {
			return // nothing picked
		}
	}
	if err := run(context.Background(), cfg, term, newRouter(cfg.File)); err != nil {
		fmt.Fprintln(os.Stderr, "clicoder:", err)
		os.Exit(1)
	}
}

// mainEvolve runs `clicoder evolve`; Ctrl+C cancels it and still removes its worktrees.
func mainEvolve() {
	ec, err := config.LoadEvolve(os.Args[2:])
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	f, err := config.ReadFile(ec.Home)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	term := &ui.Prompter{In: bufio.NewReader(os.Stdin), Out: os.Stdout}
	err = runEvolve(ctx, ec, term, newRouter(f))
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "clicoder evolve:", err)
		os.Exit(1)
	}
}
