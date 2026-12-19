package session

import "clicoder/internal/model"

// Derive rebuilds the model-visible history from a log. Pure.
// An assistant tool_use left without results (crash) gets synthetic "interrupted" errors.
func Derive(evs []Event) []model.Message {
	var out []model.Message
	for _, e := range evs {
		switch e.Kind {
		case KindUser, KindAssistant, KindToolResults:
			if e.Msg != nil {
				out = append(out, *e.Msg)
			}
		}
	}
	if n := len(out); n > 0 && out[n-1].Role == model.RoleAssistant {
		if res := interrupted(out[n-1]); len(res.Blocks) > 0 {
			out = append(out, res)
		}
	}
	return out
}

func interrupted(m model.Message) model.Message {
	res := model.Message{Role: model.RoleUser}
	for _, b := range m.Blocks {
		if b.Kind == model.BlockToolUse {
			res.Blocks = append(res.Blocks, model.Block{
				Kind: model.BlockToolResult, ToolID: b.ToolID, Text: "interrupted", IsError: true,
			})
		}
	}
	return res
}
