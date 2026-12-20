package agent

import "errors"

// ErrUnknownTool means harness.json or a session log names a tool clicoder does not have.
var ErrUnknownTool = errors.New("unknown tool")

// ErrMaxSteps means the model kept calling tools past Config.MaxSteps.
var ErrMaxSteps = errors.New("agent: too many steps in one turn")
