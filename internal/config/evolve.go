package config

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const maxK = 5

// LoadEvolve parses `clicoder evolve` flags (args after "evolve").
func LoadEvolve(args []string) (Evolve, error) {
	wd, err := os.Getwd()
	if err != nil {
		return Evolve{}, fmt.Errorf("config: %w", err)
	}
	var e Evolve
	var budget string
	fs := flag.NewFlagSet("clicoder evolve", flag.ContinueOnError)
	fs.StringVar(&e.Root, "root", wd, "project root (a git repository)")
	fs.StringVar(&e.Session, "session", "", "session id to learn from")
	fs.IntVar(&e.Last, "last", 1, "learn from the newest N sessions")
	fs.IntVar(&e.K, "k", 2, "most candidate edits to try (1-5)")
	fs.StringVar(&budget, "budget", "200k", "token budget for the whole run, e.g. 200k or 1.5M")
	fs.BoolVar(&e.Yes, "yes", false, "adopt the winner without asking")
	fs.BoolVar(&e.Global, "global", false, "edit ~/.clicoder/harness instead of the project's")
	fs.StringVar(&e.Rollback, "rollback", "", "restore the harness saved under this hash")
	if err := fs.Parse(args); err != nil {
		return Evolve{}, fmt.Errorf("config: %w", err)
	}
	if fs.NArg() > 0 {
		return Evolve{}, fmt.Errorf("config: %w: unexpected argument %q; use --session or --rollback", ErrBadFlag,
			fs.Arg(0))
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if e.Budget, err = ParseBudget(budget); err != nil {
		return Evolve{}, err
	}
	switch {
	case e.K < 1 || e.K > maxK:
		return Evolve{}, fmt.Errorf("config: %w: --k must be 1..%d", ErrBadFlag, maxK)
	case e.Last < 1:
		return Evolve{}, fmt.Errorf("config: %w: --last must be at least 1", ErrBadFlag)
	case set["session"] && set["last"]:
		return Evolve{}, fmt.Errorf("config: %w: use --session or --last, not both", ErrBadFlag)
	}
	if home, err := os.UserHomeDir(); err == nil {
		e.Home = home
	}
	return e, nil
}

// ParseBudget reads a positive token count: 200000, 200k or 1.5M.
func ParseBudget(s string) (int, error) {
	mult, num := 1.0, strings.TrimSpace(s)
	switch {
	case strings.HasSuffix(strings.ToLower(num), "k"):
		mult, num = 1e3, num[:len(num)-1]
	case strings.HasSuffix(strings.ToLower(num), "m"):
		mult, num = 1e6, num[:len(num)-1]
	}
	f, err := strconv.ParseFloat(num, 64)
	if err != nil || f*mult < 1 {
		return 0, fmt.Errorf("config: %w: --budget %q: use a positive count like 200k", ErrBadFlag, s)
	}
	return int(f * mult), nil
}
