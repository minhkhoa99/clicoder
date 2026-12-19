package tool

import "errors"

var (
	ErrOutsideRoot = errors.New("path is outside the project root")
	ErrBadInput    = errors.New("bad tool input")
	ErrNoMatch     = errors.New("old text not found")
	ErrAmbiguous   = errors.New("old text occurs more than once; add surrounding lines")
	ErrExists      = errors.New("file already exists; pass the current text as old")
)

// ErrProtected means the path is inside a directory the agent may not write (.git).
var ErrProtected = errors.New("path is protected")
