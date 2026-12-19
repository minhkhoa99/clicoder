package config

import (
	"flag"
	"fmt"
	"os"
	"slices"
)

var (
	efforts = []string{"low", "medium", "high", "xhigh", "max"}

	// DefaultAllow are read-only commands that run without asking. go test/build/vet are left
	// out: they run repo code, which the agent edits without asking.
	DefaultAllow = []string{"git status*", "git diff*", "git log*"}

	// DefaultDeny are shell commands that never run, even with --yes. A guard rail, not a sandbox.
	DefaultDeny = []string{
		"rm -r*", "rm -fr*", "rm * -r*", "remove-item *-r*", "ri *-r*", "rd *", "rmdir *", "del *", "erase *",
		"git *push*", "git *reset *--hard*", "git *clean *-f*", "format*",
	}
)

// Load parses args (without the program name). Flags beat environment.
func Load(args []string, getenv func(string) string) (Config, error) {
	wd, err := os.Getwd()
	if err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	c := Config{Allow: DefaultAllow, Deny: DefaultDeny}
	fs := flag.NewFlagSet("clicoder", flag.ContinueOnError)
	fs.StringVar(&c.Model, "model", or(getenv("CLICODER_MODEL"), "claude-opus-5-5"), "model id")
	fs.StringVar(&c.Effort, "effort", "medium", "low|medium|high|xhigh|max")
	fs.StringVar(&c.Root, "root", wd, "project root")
	fs.StringVar(&c.Resume, "resume", "", "session id to resume")
	fs.BoolVar(&c.Yes, "yes", false, "run shell commands without asking (deny list still applies)")
	fs.BoolVar(&c.Quiet, "quiet", false, "hide the cost band")
	if err := fs.Parse(args); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	c.Explicit = map[string]bool{"model": getenv("CLICODER_MODEL") != ""}
	fs.Visit(func(f *flag.Flag) { c.Explicit[f.Name] = true })
	if !slices.Contains(efforts, c.Effort) {
		return Config{}, fmt.Errorf("config: %w (got %q)", ErrBadEffort, c.Effort)
	}
	return c, nil
}

func or(v, def string) string {
	if v != "" {
		return v
	}
	return def
}
