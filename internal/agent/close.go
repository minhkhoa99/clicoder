package agent

import (
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"errors"
)

// kept reports whether a response becomes part of the model-visible history.
func kept(resp model.Response) bool {
	return resp.Stop != model.StopRefusal && len(resp.Message.Blocks) > 0
}

// answerUnrun gives every tool_use of a response that stopped for another reason
// (max_tokens cut the input) an error result, so the next request stays valid.
func (a *Agent) answerUnrun(resp model.Response) error {
	if !kept(resp) {
		return nil
	}
	var results []model.Block
	for _, b := range resp.Message.Blocks {
		if b.Kind == model.BlockToolUse {
			results = append(results, model.Block{
				Kind: model.BlockToolResult, ToolID: b.ToolID,
				Text: "not run: response stopped (" + resp.Stop.String() + ")", IsError: true,
			})
		}
	}
	if len(results) == 0 {
		return nil
	}
	return a.record(session.KindToolResults, model.Message{Role: model.RoleUser, Blocks: results})
}

// closeReply logs a short assistant note when a turn ends without a reply, so the next
// user message is not read as a continuation of the request that was abandoned.
func (a *Agent) closeReply(reason string) error {
	// A trailing system message (env) needs the note too: the API takes one only last or
	// before an assistant turn, and the next turn starts with a user message.
	if n := len(a.History); n == 0 || a.History[n-1].Role == model.RoleAssistant {
		return nil
	}
	note := model.Message{Role: model.RoleAssistant, Blocks: []model.Block{
		{Kind: model.BlockText, Text: "[no reply: " + reason + "]"},
	}}
	return a.record(session.KindAssistant, note)
}

func noReplyReason(res TurnResult, cause error) string {
	switch {
	case errors.Is(cause, context.Canceled):
		return "cancelled by user"
	case errors.Is(cause, ErrMaxSteps):
		return "step limit reached"
	case errors.Is(cause, ErrBlocked): // the hook's reason reaches the model through this note
		return cause.Error()
	case cause != nil:
		return "error"
	case res.Stop == model.StopRefusal:
		return "refused"
	case res.Stop == model.StopMaxTokens:
		return "stopped at max_tokens"
	}
	return "empty reply"
}

// turnStatus names how a turn ended. "done" means a usable reply; a turn that ended
// without one says why, so `clicoder evolve` never counts it as finished work. Pure.
func turnStatus(res TurnResult, cause error) string {
	switch {
	case errors.Is(cause, context.Canceled):
		return "cancelled"
	case cause != nil:
		return "error: " + cause.Error()
	case res.Stop == model.StopRefusal:
		return "refused"
	case res.Stop == model.StopMaxTokens:
		return "max_tokens"
	case res.Text == "":
		return "empty"
	}
	return "done"
}
