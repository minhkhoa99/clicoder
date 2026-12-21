package tool

import "errors"

var (
	ErrOutsideRoot = errors.New("path is outside the project root")
	ErrBadInput    = errors.New("bad tool input")
	ErrNoMatch     = errors.New("old text not found")
	ErrAmbiguous   = errors.New("old text occurs more than once; add surrounding lines")
	ErrExists      = errors.New("file already exists; pass the current text as old")
)

// ErrNotRepo means the directory is not the top of a git repository.
var ErrNotRepo = errors.New("not a git repository")

// ErrNotTop means the directory is inside a git repository but is not its top.
var ErrNotTop = errors.New("not the top of the git repository")

// ErrProtected means the path is inside a directory the agent may not write (.git).
var ErrProtected = errors.New("path is protected")

// ErrNotKept means a file's content before a change was not kept (over 1 MiB or unreadable): /undo cannot
// restore it.
var ErrNotKept = errors.New("content was not kept")
