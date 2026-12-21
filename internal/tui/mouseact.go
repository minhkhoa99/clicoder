package tui

import "slices"

// wheelRows is how far one wheel step scrolls the transcript.
const wheelRows = 3

// mouseKey scrolls the transcript on a wheel step, and opens or closes the tool block a click lands on.
// The welcome screen has neither, and a dialog, popup or panel over the transcript keeps it still.
func mouseKey(s State, ev Event) State {
	covered := s.Help || s.Pop.Kind != PopNone || s.Ask != nil || s.Confirm != nil || s.Connect != nil
	if covered || len(s.Log) == 0 && !s.Busy {
		return s
	}
	switch ev.Key {
	case KeyWheelUp:
		return wheel(s, -wheelRows)
	case KeyWheelDown:
		return wheel(s, wheelRows)
	}
	i := entryAt(s, ev.Y)
	if i < 0 || s.Log[i].Kind != EntryTool {
		return s
	}
	s.Log = slices.Clone(s.Log)
	s.Log[i].Open = !s.Log[i].Open
	return s
}

// wheel scrolls the transcript n rows, negative is up; reaching the end follows it again.
func wheel(s State, n int) State {
	bottom := max(len(transcriptRows(s, s.W))-chatAreaH(s), 0)
	if s.Follow {
		s.Top = bottom
	}
	s.Top = min(max(s.Top+n, 0), bottom)
	s.Follow = s.Top == bottom
	if s.Follow {
		s.NewBelow = false
	}
	return s
}

// entryAt is the index of the entry drawn on screen row y, or -1: drawMessages's layout, read backwards.
func entryAt(s State, y int) int {
	areaH := chatAreaH(s)
	counts := make([]int, len(s.Log))
	total := 0
	for i, e := range s.Log {
		counts[i] = len(entryRows(e, s.W-4, s.Busy && i == len(s.Log)-1))
		total += counts[i] + min(i, 1) // a blank row between entries
	}
	start := max(total-areaH, 0)
	if !s.Follow {
		start = min(s.Top, start)
	}
	end := min(start+areaH, total)
	row := start + y - max(areaH-(end-start), 0)
	if y < 0 || y >= areaH || row < start || row >= end {
		return -1
	}
	for i, n := range counts {
		if row < n {
			return i
		}
		row -= n + 1
		if row < 0 {
			return -1 // the blank row
		}
	}
	return -1
}
