package tui

import "slices"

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

// undone puts the undone turn's text back in the input box and drops the turn from the transcript: from its
// user entry on.
func undone(s State, text string) State {
	s.Input = setInput(s.Input, text)
	for i, e := range slices.Backward(s.Log) {
		if e.Kind == EntryUser {
			s.Log = slices.Clip(s.Log[:i])
			break
		}
	}
	return s
}

// drawConfirm draws the warnings in a panel whose last row is bottom, above the input box.
func drawConfirm(f *Frame, lines []string, bottom, w int) {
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
