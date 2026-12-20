package hook

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
)

// Payload is what a handler sees; external hooks get it as JSON on stdin.
// Keys follow Claude Code's hook input so existing hook scripts are easy to adapt.
type Payload struct {
	Event      string          `json:"hook_event_name"`
	Session    string          `json:"session_id"`
	Parent     string          `json:"parent_session_id,omitempty"` // set when a subagent fires the event
	Cwd        string          `json:"cwd"`
	Step       int             `json:"step,omitempty"`
	Model      string          `json:"model,omitempty"`
	Messages   int             `json:"messages,omitempty"`
	PrefixHash string          `json:"prefix_hash,omitempty"`
	Tool       string          `json:"tool_name,omitempty"`
	Input      json.RawMessage `json:"tool_input,omitempty"`
	Output     *string         `json:"tool_response,omitempty"` // set on post-tool, even when empty
	IsError    *bool           `json:"is_error,omitempty"`      // set on post-tool, even when false
	Status     string          `json:"status,omitempty"`
	Steps      int             `json:"steps,omitempty"`
	Test       string          `json:"test,omitempty"`
	Usage      *model.Usage    `json:"usage,omitempty"`
}

// Result is a handler's decision. A nil Input leaves the tool input unchanged.
type Result struct {
	Block  bool
	Reason string
	Input  json.RawMessage
}

// Handler reacts to one event.
type Handler func(ctx context.Context, p Payload) Result

// Bus holds handlers per event, in registration order. The zero value is ready to use.
type Bus struct {
	handlers map[Name][]Handler
}

// Spec is one external hook from hooks.json.
type Spec struct {
	Event   string `json:"event"`
	Match   string `json:"match,omitempty"`
	Command string `json:"command"`
	Timeout int    `json:"timeout,omitempty"` // seconds; 0 = 10
}

// Runner turns Specs into handlers that run commands through Exec in Dir.
type Runner struct {
	Exec func(context.Context, model.Command) (model.CommandResult, error)
	Dir  string
	Warn func(string)
}

// hooksFile is the shape of hooks.json.
type hooksFile struct {
	Hooks []Spec `json:"hooks"`
}
