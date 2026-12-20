// Package hook is the event bus: Go handlers and external commands run at fixed points of
// the agent loop and may block what happens next.
package hook

//go:generate stringer -type=Name

// Name is one of the five hook events.
type Name uint8

const (
	PreStep Name = iota
	PreRequest
	PreTool
	PostTool
	TurnEnd
)
