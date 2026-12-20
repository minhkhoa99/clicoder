package hook

import "errors"

// ErrBadHooks means a hooks.json file is malformed.
var ErrBadHooks = errors.New("bad hooks.json")

// ErrNoHome means there is no user home to record trust in.
var ErrNoHome = errors.New("no user home directory")
