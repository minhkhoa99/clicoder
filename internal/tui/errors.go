package tui

import "errors"

// ErrNotTerminal means stdin or stdout is not an interactive terminal.
var ErrNotTerminal = errors.New("not a terminal")

// ErrNotSaved means Providers.Use switched the model but could not save the choice for the next start.
var ErrNotSaved = errors.New("switched, but not saved for next time")
