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
	Shell(ctx context.Context, cmd string, emit func(AgentEvent)) TurnEnd // "!cmd"; its output goes with the next turn
	Reset()                                                               // /new: the next turn starts a new session
	// Undo rewinds the last turn: without force, warnings go to the user first (AgentUndoAsk).
	Undo(ctx context.Context, force bool, emit func(AgentEvent)) TurnEnd
}

// Providers adds providers and switches models for the UI; cmd implements it next to the Backend. Fetch runs
// in a goroutine of the run loop, Save and Use on the loop itself, never during a turn.
type Providers interface {
	Fetch(ctx context.Context, baseURL, keyEnv string) ([]string, error) // the provider's models
	Save(c Connect) ([]model.ModelChoice, error)                         // add it to config.json; what /models offers now
	Use(id string) error                                                 // switch model: a new session if one is open
}
