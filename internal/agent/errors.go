package agent

import "errors"

// ErrUnknownTool means harness.json or a session log names a tool clicoder does not have.
var ErrUnknownTool = errors.New("unknown tool")

// ErrDuplicateTool means a tool list names one tool twice; the API rejects that.
var ErrDuplicateTool = errors.New("tool listed twice")

// ErrMaxSteps means the model kept calling tools past Config.MaxSteps.
var ErrMaxSteps = errors.New("agent: too many steps in one turn")
