package tui

import "errors"

// ErrNotTerminal means stdin or stdout is not an interactive terminal.
var ErrNotTerminal = errors.New("not a terminal")
