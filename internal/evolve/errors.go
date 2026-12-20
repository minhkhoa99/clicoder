package evolve

import "errors"

var (
	// ErrNoSnapshot means --rollback names a hash with no saved harness.
	ErrNoSnapshot = errors.New("no saved harness with that hash; see history/ in the harness directory")
	// ErrLink means a harness path is a link; evolve never writes through one.
	ErrLink = errors.New("harness path is a link")
)
