package agent

import "errors"

// ErrUnknownTool means harness.json or a session log names a tool clicoder does not have.
var ErrUnknownTool = errors.New("unknown tool")

// ErrDuplicateTool means a tool list names one tool twice; the API rejects that.
var ErrDuplicateTool = errors.New("tool listed twice")

// ErrBlocked means a pre-step or pre-request hook stopped the turn.
var ErrBlocked = errors.New("blocked by hook")

// ErrBadTask means a task tool call names a profile or tools that cannot run.
var ErrBadTask = errors.New("task")

// ErrMaxSteps means the model kept calling tools past Config.MaxSteps.
var ErrMaxSteps = errors.New("agent: too many steps in one turn")

// ErrNothingToCompact means /compact ran before the conversation had any message.
var ErrNothingToCompact = errors.New("nothing to compact")
