package llm

import "errors"

var (
	// errSystemPlacement: the API takes a role:"system" message only right after a user message.
	errSystemPlacement = errors.New("llm: system message must follow a user message")

	// ErrUnknownProvider means a model id has a "<provider>/" prefix clicoder does not know.
	ErrUnknownProvider = errors.New("unknown provider; add it to ~/.clicoder/config.json (or with /connect in the UI)")

	// ErrNoKey means the provider's API key env var is empty.
	ErrNoKey = errors.New("API key not set")
)
