package tui

import (
	"slices"
	"strconv"
	"strings"
)

const (
	maxToolRows = 200 // rows of output or diff an open block shows
	maxToolCols = 400 // columns of one output row kept
)

// toolEntry is the transcript block of a tool call: edits and writes open, with their diff.
func toolEntry(ev AgentEvent) Entry {
	tool, arg := toolLine(ev.Tool, ev.Input)
	e := Entry{Kind: EntryTool, ID: ev.ID, Tool: tool, Arg: arg}
	parts := strings.Split(ev.Tool, " › ")
	if base := parts[len(parts)-1]; base == "edit" || base == "write" {
		e.Open = true
		if ev.Preview {
			e.Diff = cutRows(diffText(ev.Before, ev.After))
		}
	}
	return e
}

// toolEnd marks the block of call ev.ID done, with its result; an id not in the transcript is ignored.
func toolEnd(s State, ev AgentEvent) State {
	for i := len(s.Log) - 1; i >= 0 && ev.ID != ""; i-- {
		if s.Log[i].Kind == EntryTool && s.Log[i].ID == ev.ID && !s.Log[i].Done { // ids can repeat (call_0)
			s.Log = slices.Clone(s.Log)
			e := &s.Log[i]
			e.Done, e.Failed, e.Out = true, ev.Err, cutRows(ev.Text)
			return s
		}
	}
	return s
}

// cutRows keeps the first maxToolRows lines, each cut to maxToolCols, then "… N more lines".
func cutRows(s string) string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	more := len(lines) - maxToolRows
	lines = lines[:min(len(lines), maxToolRows)]
	for i, l := range lines {
		lines[i] = clip(l, maxToolCols)
	}
	if more > 0 {
		lines = append(lines, "… "+strconv.Itoa(more)+" more lines")
	}
	return strings.Join(lines, "\n")
}

// ctrlO opens the last tool block; when it is open, opens them all; when all are open, closes them all.
func ctrlO(s State) State {
	last, closed := -1, false
	for i, e := range s.Log {
		if e.Kind == EntryTool {
			last, closed = i, closed || !e.Open
		}
	}
	if last < 0 {
		return s
	}
	s.Log = slices.Clone(s.Log)
	if !s.Log[last].Open {
		s.Log[last].Open = true
		return s
	}
	for i := range s.Log {
		if s.Log[i].Kind == EntryTool {
			s.Log[i].Open = closed
		}
	}
	return s
}

// toolRows draws a block: "▸ Name arg" and ✓ or ✗ once done; open, the diff (and an error under it) or the
// output, 4 columns in.
func toolRows(e Entry, tw int) []mdLine {
	mark, end, endSt := "▸ ", "", Style{FG: colGreen}
	if e.Open {
		mark = "▾ "
	}
	switch {
	case e.Done && e.Failed:
		end, endSt = " ✗", Style{FG: colRed}
	case e.Done:
		end = " ✓"
	}
	head := mdLine{{Text: mark, St: stGray}, {Text: e.Tool, St: Style{FG: colWhite, Bold: true}}}
	if e.Arg != "" {
		argW := max(tw-strWidth(mark+e.Tool+end)-1, 1)
		head = append(head, span{Text: " " + ellipsis(e.Arg, argW), St: stGray})
	}
	rows := []mdLine{append(head, span{Text: end, St: endSt})}
	if !e.Open {
		return rows
	}
	pad, inner := span{Text: "    ", St: stText}, max(tw-4, 1)
	if e.Diff != "" {
		for _, l := range diffRows(e.Diff, inner) {
			rows = append(rows, append(mdLine{pad}, l...))
		}
	}
	if e.Out != "" && (e.Diff == "" || e.Failed) {
		for _, l := range strings.Split(e.Out, "\n") {
			rows = append(rows, mdLine{pad, {Text: clip(l, inner), St: stGray}})
		}
	}
	return rows
}
