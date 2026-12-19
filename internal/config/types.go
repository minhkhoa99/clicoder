// Package config reads flags and environment.
package config

// Config is the CLI's run configuration.
type Config struct {
	Model  string
	Effort string
	Root   string
	Resume string
	Yes    bool
	Quiet  bool
	Allow  []string
	Deny   []string
}
