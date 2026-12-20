package config

import "errors"

// ErrBadEffort means --effort is not one of low|medium|high|xhigh|max.
var ErrBadEffort = errors.New("effort must be one of low, medium, high, xhigh, max")

// errNoHome means config.json cannot be written: the user's home directory is unknown.
var errNoHome = errors.New("unknown home directory; cannot write config.json")

// ErrBadFlag means an evolve flag is out of range or conflicts with another.
var ErrBadFlag = errors.New("bad flag")
