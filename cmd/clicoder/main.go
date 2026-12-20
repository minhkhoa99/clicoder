// Command clicoder is a lightweight coding agent for the terminal.
package main

import (
	"bufio"
	"clicoder/internal/config"
	"clicoder/internal/llm"
	"clicoder/internal/ui"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "evolve" {
		mainEvolve()
		return
	}
	cfg, err := config.Load(os.Args[1:], os.Getenv)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	term := &ui.Prompter{In: bufio.NewReader(os.Stdin), Out: os.Stdout}
	if err := run(context.Background(), cfg, term, llm.NewRouter(os.Getenv)); err != nil {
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	term := &ui.Prompter{In: bufio.NewReader(os.Stdin), Out: os.Stdout}
	err = runEvolve(ctx, ec, term, llm.NewRouter(os.Getenv))
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "clicoder evolve:", err)
		os.Exit(1)
	}
}
