package main

import "errors"

var (
	// errBadSessionID means --resume named something that is not a bare session id.
	errBadSessionID = errors.New("session id must be a bare name, not a path")

	// errSessionSetting means a flag tried to change a resumed session's model or effort.
	errSessionSetting = errors.New("model and effort are fixed per session; start a new session to change them")
)
