package session

import "errors"

// ErrNotFound means the session file does not exist.
var ErrNotFound = errors.New("session not found")
