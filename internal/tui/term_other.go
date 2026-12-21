//go:build !windows && !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly

package tui

const (
	enterExtra = ""
	leaveExtra = ""
	mouseOn    = ""
)

// openConsole: raw mode is not implemented on this system.
func openConsole(bool) (console, error) { return nil, ErrNotTerminal }
