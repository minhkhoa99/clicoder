package main

import "errors"

// errBadSessionID means --resume named something that is not a bare session id.
var errBadSessionID = errors.New("session id must be a bare name, not a path")
