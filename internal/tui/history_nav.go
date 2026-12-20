package tui

import (
	"maps"
	"slices"
)

// vertical moves to the line above or below at the same display column; on the first or last line
// it browses history.
func (e Editor) vertical(up bool) Editor {
	start, end := e.lineStart(e.Cur), e.lineEnd(e.Cur)
	switch {
	case up && start == 0:
		return e.histPrev()
	case !up && end == len(e.Buf):
		return e.histNext()
	}
	col := strWidth(string(e.Buf[start:e.Cur]))
	next := end + 1
	if up {
		next = e.lineStart(start - 1)
	}
	e.Cur = e.atColumn(next, col)
	return e
}

// atColumn is the last cluster boundary on the line starting at i whose display column is <= col.
func (e Editor) atColumn(i, col int) int {
	end, w := e.lineEnd(i), 0
	for i < end && w+clusterWidth(e.Buf, i) <= col {
		w += clusterWidth(e.Buf, i)
		i = clusterEnd(e.Buf, i)
	}
	return i
}

// histPrev shows the previous history entry.
func (e Editor) histPrev() Editor {
	if e.HistPos <= 0 || e.HistPos > len(e.Hist) {
		return e
	}
	e = e.leaveEntry()
	e.HistPos--
	return e.loadEntry()
}

// histNext shows the next history entry, or the draft after the newest.
func (e Editor) histNext() Editor {
	if e.HistPos >= len(e.Hist) {
		return e
	}
	e = e.leaveEntry()
	e.HistPos++
	return e.loadEntry()
}

// leaveEntry keeps the text being left: the draft, or the edits made to a history entry.
func (e Editor) leaveEntry() Editor {
	if e.HistPos == len(e.Hist) {
		e.Draft = slices.Clone(e.Buf)
		return e
	}
	e.Edits = maps.Clone(e.Edits)
	if e.Edits == nil {
		e.Edits = map[int][]rune{}
	}
	e.Edits[e.HistPos] = slices.Clone(e.Buf)
	return e
}

// loadEntry shows the entry at HistPos: the draft past the newest, an edited copy, or the entry.
func (e Editor) loadEntry() Editor {
	edited, ok := e.Edits[e.HistPos]
	switch {
	case e.HistPos == len(e.Hist):
		e.Buf = slices.Clone(e.Draft)
	case ok:
		e.Buf = slices.Clone(edited)
	default:
		e.Buf = []rune(e.Hist[e.HistPos])
	}
	e.Cur = len(e.Buf)
	return e
}
