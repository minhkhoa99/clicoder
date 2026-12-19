package llm

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"fmt"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// Stream sends req, calls onText for each text delta, and returns the complete response.
func (a *Anthropic) Stream(ctx context.Context, req model.Request, onText func(string)) (model.Response, error) {
	params, err := buildParams(req)
	if err != nil {
		return model.Response{}, err
	}
	stream := a.client.Beta.Messages.NewStreaming(ctx, params)
	defer func() { _ = stream.Close() }() // read side; errors surface via stream.Err
	var msg anthropic.BetaMessage
	for stream.Next() {
		ev := stream.Current()
		if err := msg.Accumulate(ev); err != nil {
			return model.Response{}, fmt.Errorf("llm accumulate: %w", err)
		}
		if d, ok := ev.AsAny().(anthropic.BetaRawContentBlockDeltaEvent); ok {
			if t, ok := d.Delta.AsAny().(anthropic.BetaTextDelta); ok {
				onText(t.Text)
			}
		}
	}
	if err := stream.Err(); err != nil {
		return model.Response{}, fmt.Errorf("llm stream: %w", err)
	}
	return toResponse(msg)
}

func toResponse(msg anthropic.BetaMessage) (model.Response, error) {
	out := model.Response{
		Message: model.Message{Role: model.RoleAssistant, Blocks: make([]model.Block, 0, len(msg.Content))},
		Stop:    stopOf(msg.StopReason),
		Usage: model.Usage{
			Input: int(msg.Usage.InputTokens), Output: int(msg.Usage.OutputTokens),
			CacheRead: int(msg.Usage.CacheReadInputTokens), CacheWrite: int(msg.Usage.CacheCreationInputTokens),
		},
	}
	if out.Stop == model.StopRefusal {
		out.RefusalCategory = string(msg.StopDetails.Category)
	}
	for _, c := range afterFallback(msg.Content) {
		b, err := blockOf(c)
		if err != nil {
			return model.Response{}, err
		}
		out.Message.Blocks = append(out.Message.Blocks, b)
	}
	return out, nil
}

// blockOf keeps the block as request-shaped JSON in Raw so it is replayed exactly and stays small.
func blockOf(c anthropic.BetaContentBlockUnion) (model.Block, error) {
	raw, err := json.Marshal(c.ToParam())
	if err != nil {
		return model.Block{}, fmt.Errorf("llm block: %w", err)
	}
	b := model.Block{Kind: model.BlockText, Raw: raw}
	switch c.Type {
	case "text":
		b.Text = c.Text
	case "thinking", "redacted_thinking":
		b.Kind = model.BlockThinking
	case "tool_use":
		b.Kind, b.ToolID, b.ToolName, b.Input = model.BlockToolUse, c.ID, c.Name, c.Input
	}
	return b, nil
}

func stopOf(r anthropic.BetaStopReason) model.StopReason {
	switch r {
	case anthropic.BetaStopReasonEndTurn:
		return model.StopEndTurn
	case anthropic.BetaStopReasonToolUse:
		return model.StopToolUse
	case anthropic.BetaStopReasonMaxTokens:
		return model.StopMaxTokens
	case anthropic.BetaStopReasonRefusal:
		return model.StopRefusal
	}
	return model.StopOther
}

// afterFallback drops what the declined attempt produced before the last fallback block,
// except text: the API forbids echoing it, and its tool calls must not run.
func afterFallback(content []anthropic.BetaContentBlockUnion) []anthropic.BetaContentBlockUnion {
	last := -1
	for i, c := range content {
		if c.Type == "fallback" {
			last = i
		}
	}
	if last < 0 {
		return content
	}
	out := make([]anthropic.BetaContentBlockUnion, 0, len(content))
	for i, c := range content {
		if i >= last || c.Type == "text" {
			out = append(out, c)
		}
	}
	return out
}
