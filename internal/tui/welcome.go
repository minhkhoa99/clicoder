package tui

import "time"

const (
	hintFull  = "shift+tab mode   ctrl+p commands"
	hintShort = "shift+tab mode"
)

// welcome draws the screen shown before the first message where homeLayout puts each part, with the
// cwd and version in the bottom corners.
func welcome(f *Frame, s State, now time.Time) {
	l := homeLayout(s.W, s.H, s.Input.Buf)
	if l.Logo > 0 && (s.Pop.Kind == PopNone || s.Pop.dialog()) {
		drawLogo(f, l.LogoY, l.Logo) // a popup above the box takes the logo's rows; the box does not move
	}
	b := boxSpec{rect: rect{l.Left, l.BoxY, l.W}, Pad: l.Pad, Rows: l.Rows}
	drawInput(f, s, b)
	end := l.Left + l.W - 1 // the box text's right edge
	switch {
	case now.Before(s.QuitAt):
		f.Right(end, l.NoticeY, quitHint, on(colGray))
	case noticeShown(s, now):
		f.Text(l.Left+2, l.NoticeY, ellipsis(s.Notice, l.W-2), on(colGray))
	case s.Connect != nil:
		f.Text(l.Left+2, l.NoticeY, ellipsis(connectPrompt(*s.Connect), l.W-2), on(colOrange))
	default:
		keyHints(f, end, l.NoticeY, l.W-2)
	}
	cwdW := s.W - 2
	if s.Version != "" {
		cwdW -= strWidth(s.Version) + 1
	}
	f.Text(1, s.H-1, clipLeft(s.Cwd, cwdW), on(colGray))
	f.Right(s.W-1, s.H-1, s.Version, on(colGray))
	drawPopups(f, s, b.rect, l.BoxY)
}

// keyHints draws "shift+tab mode   ctrl+p commands" ending at column end, keys in bold; only the mode
// hint when w columns do not hold both, and none when they do not hold that.
func keyHints(f *Frame, end, y, w int) {
	keyStyle := Style{FG: colWhite, BG: colBG, Bold: true}
	hint := hintFull
	if strWidth(hint) > w {
		hint = hintShort
	}
	if strWidth(hint) > w {
		return
	}
	x := end - strWidth(hint)
	x = f.Text(x, y, "shift+tab", keyStyle)
	x = f.Text(x, y, " mode", on(colGray))
	if hint == hintFull {
		x = f.Text(x, y, "   ", on(colGray))
		x = f.Text(x, y, "ctrl+p", keyStyle)
		f.Text(x, y, " commands", on(colGray))
	}
}
