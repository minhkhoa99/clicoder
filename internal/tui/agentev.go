package tui

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

const (
	askGrace   = 500 * time.Millisecond // an ask ignores keys this long after it appears
	busyNotice = "wait for the answer, or esc to stop"
	initPrompt = "Read this project (build and test commands, layout, conventions) and write AGENTS.md at its " +
		"root: short, factual, for coding agents. Overwrite it if it exists."
)

// toolNames are the names tools show under; other names are title-cased.
var toolNames = map[string]string{
	"read": "Read", "write": "Write", "edit": "Edit", "shell": "Bash", "grep": "Grep", "glob": "Glob",
	"skill": "Skill", "task": "Task",
}

// OnAgent applies one event of a running turn to the state.
func OnAgent(s State, ev AgentEvent, now time.Time) State {
	switch ev.Kind {
	case AgentText:
		if n := len(s.Log); n > 0 && s.Log[n-1].Kind == EntryAI {
			last := s.Log[n-1]
			last.Text += ev.Text // ponytail: copies the answer per chunk, O(n²) for very long answers
			s.Log = append(slices.Clip(s.Log[:n-1]), last)
		} else {
			s.Log = append(slices.Clip(s.Log), Entry{Kind: EntryAI, Text: ev.Text})
		}
		s.NewBelow = s.NewBelow || !s.Follow
	case AgentTool:
		tool, arg := toolLine(ev.Tool, ev.Input)
		s.Log = append(slices.Clip(s.Log), Entry{Kind: EntryTool, Tool: tool, Arg: arg})
		s.NewBelow = s.NewBelow || !s.Follow
	case AgentAsk:
		tool, arg := toolLine(ev.Tool, ev.Input)
		// Nothing may cover the prompt: the next key answers it.
		s.Ask, s.AskAt, s.Help, s.PopOff = &Ask{Tool: tool, Arg: arg}, now, false, s.PopOff || s.Pop.Kind != PopNone
		s.Pop = Popup{}
	case AgentWarn:
		s.Notice, s.NoticeAt = ev.Text, time.Time{}
	case AgentEnd:
		s = endTurn(s, ev.End)
	case AgentModels:
		s = connectList(s, ev)
	case AgentSaved:
		s = connectSaved(s, ev)
	}
	return noted(s, now)
}

// endTurn shows how a turn ended and frees the input.
func endTurn(s State, end TurnEnd) State {
	s.Busy, s.Ask, s.Status = false, nil, end.Status
	if end.Note != "" {
		kind := EntryNote
		if end.Err {
			kind = EntryErr
		}
		s.Log = append(slices.Clip(s.Log), Entry{Kind: kind, Text: end.Note})
		s.NewBelow = s.NewBelow || !s.Follow
	}
	return s
}

// askKey answers a pending ask: y allows, n or Esc denies, Ctrl+C denies and stops the turn. The scroll keys
// still scroll. Keys in the first askGrace were typed for the next message, so they, like Enter and other keys,
// do nothing; the input under the prompt is kept.
func askKey(s State, ev Event, now time.Time) (State, Effect) {
	if s2, ok := scrollKey(s, ev); ok { // reading the transcript helps answer
		return s2, Effect{}
	}
	plain := ev.Key == KeyRune && ev.Mod == 0
	switch {
	case ev.Key == KeyRune && ev.Rune == 'c' && ev.Mod == ModCtrl:
		s.Ask = nil
		return s, Effect{Reply: true, Cancel: true}
	case now.Before(s.AskAt.Add(askGrace)):
		return s, Effect{}
	case plain && (ev.Rune == 'y' || ev.Rune == 'Y'):
		s.Ask = nil
		return s, Effect{Reply: true, Allow: true}
	case ev.Key == KeyEsc || plain && (ev.Rune == 'n' || ev.Rune == 'N'):
		s.Ask = nil
		return s, Effect{Reply: true}
	}
	return s, Effect{}
}

// startsTurn reports whether running it would start a turn or touch the session: refused while busy.
func startsTurn(it Item) bool {
	return it.Kind == ItemCustom || it.Name == "init" || it.Name == "compact" || it.Name == "new"
}

// toolLine is a tool call's display name and main argument (path, pattern, command, name or prompt),
// on one line.
func toolLine(name string, input json.RawMessage) (tool, arg string) {
	parts := strings.Split(name, " › ")
	for i, p := range parts {
		if d, ok := toolNames[p]; ok {
			parts[i] = d
		} else if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	var in map[string]any
	_ = json.Unmarshal(input, &in) // not an object: no argument to show
	for _, k := range []string{"path", "pattern", "command", "name", "prompt"} {
		if v, ok := in[k].(string); ok {
			return strings.Join(parts, " › "), strings.Join(strings.Fields(v), " ")
		}
	}
	return strings.Join(parts, " › "), ""
}
