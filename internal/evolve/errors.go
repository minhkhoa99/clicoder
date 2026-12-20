package evolve

import "errors"

var (
	// ErrNoSnapshot means --rollback names a hash with no saved harness.
	ErrNoSnapshot = errors.New("no saved harness with that hash; see history/ in the harness directory")
	// ErrLink means a harness path is a link; evolve never writes through one.
	ErrLink = errors.New("harness path is a link")
	// ErrNotReplayable means no chosen session can be replayed on its original code.
	ErrNotReplayable = errors.New("no session to replay")
	// ErrBudget means the token budget is spent or too small for the probes.
	ErrBudget = errors.New("token budget")
)
