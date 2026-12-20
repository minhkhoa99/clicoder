package tui

import (
	"clicoder/internal/model"
	"context"
)

// console is the terminal: raw mode is on from openConsole until Restore.
type console interface {
	Size() (w, h int, err error)
	Read() ([]Event, error) // blocks; KeyResize events carry the new size
	Write(p []byte) (int, error)
	Restore() error
	Suspend() error // stop reading input and leave raw mode and the full screen, for an external program
	Resume() error  // undo Suspend
}

// Backend runs the AI for the UI; cmd implements it over agent.Agent. Calls come one at a time from a
// goroutine of the run loop; progress goes to emit, which blocks only until the loop takes it or ctx ends.
type Backend interface {
	Turn(ctx context.Context, text string, mode model.PermMode, emit func(AgentEvent)) TurnEnd
	Compact(ctx context.Context, emit func(AgentEvent)) TurnEnd
	Reset() // /new: the next turn starts a new session
}
