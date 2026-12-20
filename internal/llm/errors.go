package llm

import "errors"

// errSystemPlacement: the API takes a role:"system" message only right after a user message.
var errSystemPlacement = errors.New("llm: system message must follow a user message")
