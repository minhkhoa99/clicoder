//go:build !windows && !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly

package tui

const (
	enterExtra = ""
	leaveExtra = ""
)

// openConsole: raw mode is not implemented on this system.
func openConsole() (console, error) { return nil, ErrNotTerminal }
