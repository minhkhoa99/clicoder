// Package config reads flags and environment.
package config

// Config is the CLI's run configuration. Empty Model or Effort means "from harness.json".
type Config struct {
	Model  string
	Effort string
	Root   string
	Home   string // user home; "" when unknown, which skips the global harness layer
	Resume string
	Yes    bool
	Quiet  bool
	// TrustHooks records the project's .clicoder/hooks.json, as it is now, as trusted.
	TrustHooks bool
	// TUI insists on the full-screen UI, which `clicoder` opens anyway in a terminal; REPL insists on
	// the line REPL.
	TUI, REPL bool

	// Explicit holds the names of flags set on the command line or by environment.
	Explicit map[string]bool
}

// Evolve is the configuration of `clicoder evolve`.
type Evolve struct {
	Root     string
	Home     string // user home; "" when unknown
	Session  string // one session id to learn from; "" uses the newest Last sessions
	Rollback string // a harness hash to restore instead of evolving
	Last     int
	K        int // most candidates to probe
	Budget   int // weighted tokens for reflect and all probes together
	Yes      bool
	Global   bool // write ~/.clicoder/harness instead of the project's layer
}
