package agent

import "errors"

// ErrMaxSteps means the model kept calling tools past Config.MaxSteps.
var ErrMaxSteps = errors.New("agent: too many steps in one turn")
