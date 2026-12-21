package session

import "clicoder/internal/model"

// Derive rebuilds the model-visible history from a log. Pure.
// A compaction starts a fresh history from its summary. A rewound turn is left out. An assistant tool_use left
// without results (crash) gets synthetic "interrupted" errors.
func Derive(evs []Event) []model.Message {
	var out []model.Message
	drop := inRewound(evs)
	for i, e := range evs {
		switch {
		case e.Kind == KindCompaction && e.Msg != nil:
			out = []model.Message{*e.Msg}
		case replayed(e) && !drop[i]:
			out = append(out, *e.Msg)
		}
	}
	n := len(out)
	switch {
	case n > 0 && out[n-1].Role == model.RoleAssistant:
		if res := interrupted(out[n-1]); len(res.Blocks) > 0 {
			out = append(out, res)
		}
	case n > 0 && out[n-1].Role == model.RoleSystem:
		// Crash after the env message: the API takes a system message only last or before an
		// assistant turn, and the next turn starts with a user message.
		out = append(out, model.Message{Role: model.RoleAssistant, Blocks: []model.Block{
			{Kind: model.BlockText, Text: "[no reply: interrupted]"},
		}})
	}
	return out
}

// LoggedCount is how many messages Derive takes from the log as it is, without the
// synthetic results it may add.
func LoggedCount(evs []Event) int {
	n := 0
	drop := inRewound(evs)
	for i, e := range evs {
		switch {
		case e.Kind == KindCompaction && e.Msg != nil:
			n = 1
		case replayed(e) && !drop[i]:
			n++
		}
	}
	return n
}

// LastStart returns the last session/start payload, or nil.
func LastStart(evs []Event) *Start {
	var s *Start
	for _, e := range evs {
		if e.Kind == KindStart && e.Start != nil {
			s = e.Start
		}
	}
	return s
}

// LastInput is the prompt size of the last model call since the last compaction.
func LastInput(evs []Event) int {
	n := 0
	drop := inRewound(evs)
	for i, e := range evs {
		switch {
		case e.Kind == KindCompaction:
			n = 0
		case (e.Kind == KindAssistant || e.Kind == KindDiscarded) && e.Usage != nil && !drop[i]:
			n = e.Usage.Input + e.Usage.CacheRead + e.Usage.CacheWrite
		}
	}
	return n
}

func replayed(e Event) bool {
	switch e.Kind {
	case KindUser, KindAssistant, KindToolResults, KindSystem:
		return e.Msg != nil
	}
	return false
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

// Series is the number of compactions in the log: the request series the next request is in.
func Series(evs []Event) int {
	n := 0
	for _, e := range evs {
		if e.Kind == KindCompaction {
			n++
		}
	}
	return n
}
