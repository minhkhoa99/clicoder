// Package agent runs the model/tool loop for one session.
package agent

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
)

// Provider streams one model call.
type Provider interface {
	Stream(ctx context.Context, req model.Request, onText func(string)) (model.Response, error)
}

// Tool is one capability the model can call.
type Tool interface {
	Spec() model.ToolSpec
	Run(ctx context.Context, input json.RawMessage) (string, error)
}

// Approver asks the user before a tool call runs.
type Approver interface {
	Approve(ctx context.Context, name string, input json.RawMessage) (model.Approval, error)
}

// Sink shows progress to the user.
type Sink interface {
	OnText(text string)
	OnTool(id, name string, input json.RawMessage)
	// OnToolEnd gets the result the model sees for call id, refusals included.
	OnToolEnd(id, out string, isErr bool)
}
