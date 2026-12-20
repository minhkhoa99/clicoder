package config

import (
	"clicoder/internal/model"
	"cmp"
	"flag"
	"fmt"
	"os"
)

// Load parses args (without the program name). Flags beat environment; both beat config.json, which
// beats harness.json.
func Load(args []string, getenv func(string) string) (Config, error) {
	wd, err := os.Getwd()
	if err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	var c Config
	fs := flag.NewFlagSet("clicoder", flag.ContinueOnError)
	fs.StringVar(&c.Model, "model", getenv("CLICODER_MODEL"), "model id (default from harness.json)")
	fs.StringVar(&c.Effort, "effort", "", "low|medium|high|xhigh|max (default from harness.json)")
	fs.StringVar(&c.Root, "root", wd, "project root")
	fs.StringVar(&c.Resume, "resume", "", "session id to resume")
	fs.BoolVar(&c.Yes, "yes", false, "run shell commands without asking (deny list still applies)")
	fs.BoolVar(&c.Quiet, "quiet", false, "hide the cost band")
	fs.BoolVar(&c.TUI, "tui", false, "full-screen UI, the default in a terminal")
	fs.BoolVar(&c.REPL, "repl", false, "line REPL instead of the full-screen UI")
	fs.BoolVar(&c.TrustHooks, "trust-hooks", false, "trust the project's .clicoder/hooks.json as it is now, then run")
	if err := fs.Parse(args); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	c.Explicit = map[string]bool{"model": getenv("CLICODER_MODEL") != ""}
	fs.Visit(func(f *flag.Flag) { c.Explicit[f.Name] = true })
	if c.Effort != "" && !model.ValidEffort(c.Effort) {
		return Config{}, fmt.Errorf("config: %w (got %q)", ErrBadEffort, c.Effort)
	}
	if home, err := os.UserHomeDir(); err == nil {
		c.Home = home // unknown home: no global harness layer
	}
	if c.File, err = ReadFile(c.Home); err != nil {
		return Config{}, err
	}
	c.Model = cmp.Or(c.Model, c.File.Model) // not explicit: a resumed session keeps its own model
	return c, nil
}
