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
)

func main() {
	cfg, err := config.Load(os.Args[1:], os.Getenv)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	term := &ui.Prompter{In: bufio.NewReader(os.Stdin), Out: os.Stdout}
	if err := run(context.Background(), cfg, term, llm.NewAnthropic()); err != nil {
		fmt.Fprintln(os.Stderr, "clicoder:", err)
		os.Exit(1)
	}
}
