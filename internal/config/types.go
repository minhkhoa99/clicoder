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

	// Explicit holds the names of flags set on the command line or by environment.
	Explicit map[string]bool
}
