package session

import (
	"clicoder/internal/model"
	"slices"
	"time"
)

// PlanUndo says what undoing the last turn still in the history takes. child reads a subagent's log by id;
// it is the only IO. A compaction after the turn started refuses: the summary already holds the turn.
func PlanUndo(evs []Event, child func(id string) ([]Event, error)) (Undo, error) {
	start, turn := lastTurn(evs)
	if start < 0 {
		return Undo{}, ErrNothingToUndo
	}
	for _, e := range evs[start+1:] {
		if e.Kind == KindCompaction {
			return Undo{}, ErrPastCompaction
		}
	}
	end := len(evs)
	if i := slices.IndexFunc(evs[start+1:], func(e Event) bool { return e.Kind == KindUser }); i >= 0 {
		end = start + 1 + i
	}
	u := Undo{Turn: turn}
	if m := evs[start].Msg; m != nil && len(m.Blocks) > 0 {
		u.Text = m.Blocks[0].Text
	}
	seen := map[string]bool{}
	if err := u.collect(evs[start:end], child, seen); err != nil {
		return Undo{}, err
	}
	since := spanEnd(evs[start:end])
	for i := range u.Files {
		u.Files[i].Since = restoredAt(evs, u.Files[i].Before.Path, since)
	}
	return u, nil
}

// lastTurn is the index of the last user event not rewound, and its turn number; -1 when there is none.
func lastTurn(evs []Event) (start, turn int) {
	drop := inRewound(evs)
	start, n := -1, 0
	for i, e := range evs {
		if e.Kind == KindUser {
			n++
			if !drop[i] {
				start, turn = i, n
			}
		}
	}
	return start, turn
}

// collect adds the span's first file states and shell calls, reading the logs of the subagents it started.
func (u *Undo) collect(span []Event, child func(id string) ([]Event, error), seen map[string]bool) error {
	for _, e := range span {
		switch {
		case e.Kind == KindFileBefore && e.File != nil && !seen[e.File.Path]:
			seen[e.File.Path] = true
			u.Files = append(u.Files, UndoFile{Before: *e.File})
		case e.Kind == KindAssistant && e.Msg != nil:
			u.Shell = u.Shell || slices.ContainsFunc(e.Msg.Blocks, func(b model.Block) bool { return b.ToolName == "shell" })
		case e.Kind == KindSubagent && e.Link != nil:
			sub, err := child(e.Link.ID)
			if err != nil {
				return err
			}
			if err := u.collect(sub, child, seen); err != nil {
				return err
			}
		}
	}
	return nil
}

// spanEnd is when the turn ended: its last turn-end event, else its last event.
func spanEnd(span []Event) time.Time {
	end := span[len(span)-1].At
	for _, e := range span {
		if e.Kind == KindTurnEnd {
			end = e.At
		}
	}
	return end
}

// restoredAt is since, or the time of a later rewind that restored path.
func restoredAt(evs []Event, path string, since time.Time) time.Time {
	for _, e := range evs {
		if e.Kind == KindRewind && e.Rewind != nil && e.At.After(since) && slices.Contains(e.Rewind.Paths, path) {
			since = e.At
		}
	}
	return since
}
