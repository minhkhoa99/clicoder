package config

import (
	"flag"
	"fmt"
	"os"
	"slices"
)

var (
	efforts = []string{"low", "medium", "high", "xhigh", "max"}

	// DefaultAllow are shell commands that run without asking (single commands only).
	DefaultAllow = []string{"go test *", "go vet *", "go build *", "git status*", "git diff*", "git log*"}

	// DefaultDeny are shell commands that never run, even with --yes.
	DefaultDeny = []string{"rm -rf *", "Remove-Item * -Recurse*", "git push*", "git reset --hard*", "format *"}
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
