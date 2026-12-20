package tui

import "slices"

// vertical moves to the line above or below; on the first or last line it browses history.
func (e Editor) vertical(up bool) Editor {
	start, end := e.lineStart(e.Cur), e.lineEnd(e.Cur)
	switch {
	case up && start == 0:
		return e.histPrev()
	case !up && end == len(e.Buf):
		return e.histNext()
	}
	col := e.Cur - start
	next := end + 1
	if up {
		next = e.lineStart(start - 1)
	}
	e.Cur = min(next+col, e.lineEnd(next))
	return e
}

// histPrev shows the previous history entry, saving the draft when browsing starts.
func (e Editor) histPrev() Editor {
	if e.HistPos <= 0 || e.HistPos > len(e.Hist) {
		return e
	}
	if e.HistPos == len(e.Hist) {
		e.Draft = slices.Clone(e.Buf)
	}
	e.HistPos--
	e.Buf = []rune(e.Hist[e.HistPos])
	e.Cur = len(e.Buf)
	return e
}

// histNext shows the next history entry, or the draft after the newest.
func (e Editor) histNext() Editor {
	if e.HistPos >= len(e.Hist) {
		return e
	}
	e.HistPos++
	e.Buf = []rune(e.Hist[min(e.HistPos, len(e.Hist)-1)])
	if e.HistPos == len(e.Hist) {
		e.Buf = slices.Clone(e.Draft)
	}
	e.Cur = len(e.Buf)
	return e
}
