package tui

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// confirmKey answers /undo's warnings: Enter undoes anyway, Esc cancels; other keys wait.
func confirmKey(s State, ev Event) (State, Effect) {
	switch ev.Key {
	case KeyEnter:
		s.Confirm, s.Busy, s.Follow = nil, true, true
		return s, Effect{Undo: true, Force: true}
	case KeyEsc:
		s.Confirm = nil
	}
	return s, Effect{}
}

// undone drops the undone turn from the transcript, from its user entry on, and puts what the user typed back
// in the input box; text is the fallback when the entry is gone (/clear). "!" blocks after it stay: their
// output still goes with the next message.
func undone(s State, text string) State {
	i := lastSent(s.Log)
	if i < 0 {
		s.Input = setInput(s.Input, text)
		return s
	}
	s.Input = setInput(s.Input, cmp.Or(s.Log[i].Typed, s.Log[i].Text))
	log := slices.Clip(s.Log[:i])
	for _, e := range s.Log[i+1:] {
		if e.Kind == EntryTool && strings.HasPrefix(e.ID, "user-") {
			log = append(log, e)
		}
	}
	s.Log = log
	return s
}

// lastSent is the index of the last user entry that reached the model, -1 when there is none.
func lastSent(log []Entry) int {
	for i, e := range slices.Backward(log) {
		if e.Kind == EntryUser && !e.Lost {
			return i
		}
	}
	return -1
}

// drawConfirm draws the warnings in a panel whose last row is bottom, above the input box; what does not fit
// is counted.
func drawConfirm(f *Frame, lines []string, bottom, w int) {
	if room := max(bottom-1, 1); len(lines) > room { // title and key line take 2 rows of bottom+1
		n := len(lines) - room + 1
		lines = append(slices.Clip(lines[:room-1]), "… "+strconv.Itoa(n)+" more")
	}
	rows := len(lines) + 2
	y := max(bottom-rows+1, 0)
	for i := y; i <= bottom; i++ {
		f.Fill(1, i, w, box(0))
	}
	f.Text(3, y, "Undo the last turn?", Style{FG: colWhite, BG: colInputBG, Bold: true})
	for i, l := range lines {
		f.Text(3, y+1+i, ellipsis(l, w-4), box(colOrange))
	}
	f.Text(3, y+1+len(lines), "enter undo anyway · esc cancel", box(colGray))
}
