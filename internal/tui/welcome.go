package tui

import "time"

// welcome draws the screen shown before the first message: logo, input box and key hints,
// centered, with the cwd and version in the bottom corners.
func welcome(f *Frame, s State, now time.Time) {
	boxW := min(76, s.W-4)
	boxX := (s.W - boxW) / 2
	boxH := inputHeight(s, boxW)
	logo := 3
	if s.W < logoWidth+4 {
		logo = 1
	}
	if logo+1+boxH+1+2 > s.H {
		logo = 0
	}
	block := boxH + 1
	if logo > 0 {
		block += logo + 1
	}
	top := max((s.H-block)/2, 0)
	if s.Pop.Kind == PopNone || s.Pop.Kind == PopPalette {
		drawLogo(f, top, logo) // a popup above the box takes the logo's rows; the box does not move
	}
	y := top
	if logo > 0 {
		y += logo + 1
	}
	drawInput(f, s, rect{boxX, y, boxW})
	switch {
	case now.Before(s.QuitAt):
		f.Right(boxX+boxW, y+boxH, quitHint, on(colGray))
	case s.Notice != "":
		f.Text(boxX, y+boxH, ellipsis(s.Notice, boxW), on(colGray))
	default:
		keyHints(f, boxX+boxW, y+boxH)
	}
	cwdW := s.W - 2
	if s.Version != "" {
		cwdW -= strWidth(s.Version) + 1
	}
	f.Text(1, s.H-1, clipLeft(s.Cwd, cwdW), on(colGray))
	f.Right(s.W-1, s.H-1, s.Version, on(colGray))
	drawPopups(f, s, rect{boxX, y, boxW}, y)
}

// keyHints draws "shift+tab mode   ctrl+p commands" ending at column end, keys in bold.
func keyHints(f *Frame, end, y int) {
	keyStyle := Style{FG: colWhite, BG: colBG, Bold: true}
	x := end - strWidth("shift+tab mode   ctrl+p commands")
	x = f.Text(x, y, "shift+tab", keyStyle)
	x = f.Text(x, y, " mode   ", on(colGray))
	x = f.Text(x, y, "ctrl+p", keyStyle)
	f.Text(x, y, " commands", on(colGray))
}
