package harness

import "errors"

// ErrLink: a project harness path goes through a symlink or junction.
var ErrLink = errors.New("project harness: links are not followed")

// ErrBadProfile: a profiles/<name>.json is malformed or out of range.
var ErrBadProfile = errors.New("bad profile")

// ErrBadSettings reports an invalid harness.json.
var ErrBadSettings = errors.New("bad harness.json")
