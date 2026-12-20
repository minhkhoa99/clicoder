package config

import "errors"

// ErrBadEffort means --effort is not one of low|medium|high|xhigh|max.
var ErrBadEffort = errors.New("effort must be one of low, medium, high, xhigh, max")

// ErrBadFlag means an evolve flag is out of range or conflicts with another.
var ErrBadFlag = errors.New("bad flag")
