package session

import "errors"

// ErrNotFound means the session file does not exist.
var ErrNotFound = errors.New("session not found")

var (
	// ErrNothingToUndo means no turn is left in the history.
	ErrNothingToUndo = errors.New("nothing to undo")
	// ErrPastCompaction means a compaction came after the turn: its summary already holds the turn.
	ErrPastCompaction = errors.New("cannot undo past a compaction")
)
