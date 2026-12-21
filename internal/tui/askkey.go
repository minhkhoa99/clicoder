package tui

import (
	"clicoder/internal/model"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// openAsk shows the permission dialog for a call. Nothing may cover it: the next keys answer it.
func openAsk(s State, ev AgentEvent, now time.Time) State {
	tool, arg := toolLine(ev.Tool, ev.Input)
	a := Ask{Tool: tool, Arg: arg, Pattern: ev.Pattern}
	parts := strings.Split(ev.Tool, " › ")
	switch parts[len(parts)-1] {
	case "edit", "write":
		a.Edit, a.Diff = true, pendingDiff(s.Log)
		if ev.Preview { // after the hooks, which may have changed the input the block was drawn from
			a.Diff = cutRows(diffText(ev.Before, ev.After))
			s = setPendingDiff(s, a.Diff)
		}
	case "shell":
		var in struct{ Command string }
		_ = json.Unmarshal(ev.Input, &in) // bad input: the title shows what there is
		a.Command = in.Command
	}
	s.Ask, s.AskAt, s.Help, s.PopOff = &a, now, false, s.PopOff || s.Pop.Kind != PopNone
	s.Pop = Popup{}
	return s
}

// setPendingDiff gives the last call still running the diff d.
func setPendingDiff(s State, d string) State {
	for i := len(s.Log) - 1; i >= 0; i-- {
		if s.Log[i].Kind == EntryTool && !s.Log[i].Done {
			s.Log = slices.Clone(s.Log)
			s.Log[i].Diff = d
			break
		}
	}
	return s
}

// pendingDiff is the diff of the last call still running: the one asked about, as calls ask one at a time.
func pendingDiff(log []Entry) string {
	for i := len(log) - 1; i >= 0; i-- {
		if log[i].Kind == EntryTool && !log[i].Done {
			return log[i].Diff
		}
	}
	return ""
}

// askOptions are the dialog's choices: 1 allow once, 2 always (when the call has one), 3 deny.
func askOptions(a Ask) []int {
	if a.Edit || a.Pattern != "" {
		return []int{1, 2, 3}
	}
	return []int{1, 3}
}

// askKey answers the dialog: 1/2/3 at once, ↑↓ then Enter, Esc denies, Tab on Deny types a reason; Ctrl+C
// denies and stops the turn. Keys in the first askGrace were typed for the next message. The scroll keys
// scroll.
func askKey(s State, ev Event, now time.Time) (State, Effect) {
	if s2, ok := scrollKey(s, ev); ok { // reading the transcript helps answer
		return s2, Effect{}
	}
	if ev.Key == KeyRune && ev.Rune == 'c' && ev.Mod == ModCtrl {
		return closeAsk(s), Effect{Reply: true, Cancel: true}
	}
	if now.Before(s.AskAt.Add(askGrace)) {
		return s, Effect{}
	}
	if s.Ask.Reasoning {
		return reasonKey(s, ev)
	}
	a, opts := *s.Ask, askOptions(*s.Ask)
	switch {
	case ev.Key == KeyRune && ev.Mod == 0 && slices.Contains(opts, int(ev.Rune-'0')):
		return answerWith(s, int(ev.Rune-'0'))
	case ev.Key == KeyUp:
		a.Sel, a.Moved = max(a.Sel-1, 0), true
	case ev.Key == KeyDown:
		a.Sel, a.Moved = min(a.Sel+1, len(opts)-1), true
	case ev.Key == KeyEnter && ev.Mod == 0 && a.Moved:
		return answerWith(s, opts[a.Sel])
	case ev.Key == KeyEsc:
		return answerWith(s, 3)
	case ev.Key == KeyTab && ev.Mod == 0 && opts[a.Sel] == 3:
		a.Reasoning, a.Draft, a.DraftCur = true, s.Input.Text(), s.Input.Cur
		s.Input.Buf, s.Input.Cur = nil, 0
	default:
		return s, Effect{}
	}
	s.Ask = &a
	return s, Effect{}
}

// reasonKey edits the denial's reason in the input box: Enter denies with it, Esc goes back to the options.
func reasonKey(s State, ev Event) (State, Effect) {
	switch {
	case ev.Key == KeyEnter && ev.Mod == 0:
		reason := strings.TrimSpace(s.Input.Text())
		return closeAsk(s), Effect{Reply: true, Approval: model.Approval{Reason: reason}}
	case ev.Key == KeyEsc:
		a := *s.Ask
		s = closeAsk(s)
		a.Reasoning, a.Draft, a.DraftCur = false, "", 0
		s.Ask = &a
		return s, Effect{}
	case ev.Key == KeyUp || ev.Key == KeyDown: // the history is for messages
		return s, Effect{}
	}
	s.Input, _ = s.Input.Apply(ev)
	return s, Effect{}
}

// answerWith answers with option c.
func answerWith(s State, c int) (State, Effect) {
	ef := Effect{Reply: true}
	switch c {
	case 1:
		ef.Approval = model.Approval{Allow: true}
	case 2:
		ef.Approval = model.Approval{Allow: true, Always: true}
	}
	return closeAsk(s), ef
}

// closeAsk drops the dialog and puts back the input a reason replaced.
func closeAsk(s State) State {
	if s.Ask != nil && s.Ask.Reasoning {
		s.Input.Buf, s.Input.Cur = []rune(s.Ask.Draft), s.Ask.DraftCur
	}
	s.Ask = nil
	return s
}
