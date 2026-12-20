package tui

import "time"

const (
	homeMaxW     = 76
	noticeFor    = 3 * time.Second       // a notice hides after this
	resizeSettle = 30 * time.Millisecond // repaint once resizing pauses this long
)

// homeLayout places the welcome screen on a cols×rows terminal for the input buf: one column W wide,
// centered, holding the logo, a blank row, the input box, a blank row and the notice row. Rounds down
// everywhere. Under 20 rows the blank rows and the box padding go; when rows are still short, the logo,
// then input rows. The last row (cwd, version) is never covered.
func homeLayout(cols, rows int, buf []rune) homeRects {
	l := homeRects{W: min(max(cols-4, 30), homeMaxW), Pad: 1, Gap: 1, Logo: logoFor(cols, rows)}
	if cols < 36 {
		l.W = max(cols-2, 1)
	}
	l.Left = (cols - l.W) / 2
	if rows < 20 {
		l.Pad, l.Gap = 0, 0
	}
	avail := rows - 1
	if l.Logo > 0 && l.fixed()+1 > avail {
		l.Logo = 0
	}
	l.Rows = max(min(len(wrapInput(buf, l.W-3)), maxInputRows, avail-l.fixed()), 1)
	l.BoxH = 2*l.Pad + l.Rows + 2
	h := l.fixed() + l.Rows
	l.LogoY = max(min((rows-h)/2, avail-h), 0)
	l.BoxY = l.LogoY
	if l.Logo > 0 {
		l.BoxY += l.Logo + l.Gap
	}
	l.NoticeY = l.BoxY + l.BoxH + l.Gap
	return l
}

// fixed is the rows of everything but the input text: logo and its gap, box padding, the blank and
// model rows of the box, the gap and the notice row.
func (l homeRects) fixed() int {
	n := 2*l.Pad + 2 + l.Gap + 1
	if l.Logo > 0 {
		n += l.Logo + l.Gap
	}
	return n
}

// logoFor is the logo's rows: 3 block letters, 1 for the word, 0 when too narrow or too short.
func logoFor(cols, rows int) int {
	switch {
	case rows < 14 || cols < 36:
		return 0
	case cols >= 50 && logoWidth+4 <= cols:
		return 3
	}
	return 1
}

// noticeShown reports whether the notice is still up: noticeFor after it appeared.
func noticeShown(s State, now time.Time) bool {
	return s.Notice != "" && (s.NoticeAt.IsZero() || now.Before(s.NoticeAt.Add(noticeFor)))
}

// noted starts the clock of a new notice and stops the clock of a cleared one.
func noted(s State, now time.Time) State {
	switch {
	case s.Notice == "":
		s.NoticeAt = time.Time{}
	case s.NoticeAt.IsZero():
		s.NoticeAt = now
	}
	return s
}
