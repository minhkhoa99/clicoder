package harness

import "errors"

// ErrBadSettings reports an invalid harness.json.
var ErrBadSettings = errors.New("bad harness.json")
