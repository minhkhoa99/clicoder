package tui

import (
	"sync"
)

// rowCache keeps finished entries' rows: each paint and each scroll key would otherwise re-render the whole
// transcript's Markdown. ponytail: cleared when full, an LRU if sessions outgrow it. Keys hold a tool's output
// and diff, so the text they hold is counted too: bytes.
var rowCache = struct {
	sync.Mutex
	m     map[rowKey][]mdLine
	bytes int
}{m: map[rowKey][]mdLine{}}

const (
	rowCacheMax   = 1024
	rowCacheBytes = 16 << 20 // of entry text in the keys; the rows hold about as much again
)

// transcriptRows renders the transcript for a screen w wide, oldest row first; rows start at column 1.
// The last AI entry is still streaming while a turn runs.
func transcriptRows(s State, w int) []mdLine {
	var rows []mdLine
	for i, e := range s.Log {
		if i > 0 {
			rows = append(rows, nil)
		}
		rows = append(rows, entryRows(e, w-4, s.Busy && i == len(s.Log)-1)...)
	}
	return rows
}

// entryRows renders one entry, from the cache unless it is still streaming. The rows are shared: read only.
func entryRows(e Entry, tw int, partial bool) []mdLine {
	if partial {
		return renderEntry(e, tw, true)
	}
	k := rowKey{E: e, W: tw}
	rowCache.Lock()
	defer rowCache.Unlock()
	if rows, ok := rowCache.m[k]; ok {
		return rows
	}
	size := len(e.Text) + len(e.Arg) + len(e.Out) + len(e.Diff) + len(e.Typed)
	if len(rowCache.m) >= rowCacheMax || rowCache.bytes+size > rowCacheBytes {
		clear(rowCache.m)
		rowCache.bytes = 0
	}
	rows := renderEntry(e, tw, false)
	rowCache.m[k], rowCache.bytes = rows, rowCache.bytes+size
	return rows
}

// renderEntry renders one entry: "┃ " and the text for the user, else two columns of indent and the content.
func renderEntry(e Entry, tw int, partial bool) []mdLine {
	tw = max(tw, 1)
	indent := span{Text: "  ", St: stText}
	var body []mdLine
	switch e.Kind {
	case EntryUser:
		bar := span{Text: "┃ ", St: Style{FG: barColor(e.Mode)}}
		for _, l := range wrapWords(e.Text, tw) {
			body = append(body, mdLine{bar, {Text: l, St: stText}})
		}
		return body
	case EntryAI:
		body = renderMarkdown(e.Text, tw, partial)
	case EntryTool:
		body = toolRows(e, tw)
	case EntryNote, EntryErr:
		st := stGray
		if e.Kind == EntryErr {
			st = Style{FG: colRed}
		}
		for _, l := range wrapWords(e.Text, tw) {
			body = append(body, mdLine{{Text: l, St: st}})
		}
	}
	for i, l := range body {
		body[i] = append(mdLine{indent}, l...)
	}
	return body
}

// chatAreaH is the number of transcript rows: above the row over the input box.
func chatAreaH(s State) int {
	return max(s.H-1-inputRows(s, s.W-2)-2-1, 0)
}

// chatKey handles Esc while a turn runs (stop it) and the scroll keys.
func chatKey(s State, ev Event) (State, Effect, bool) {
	if ev.Key == KeyEsc && s.Busy {
		return s, Effect{Cancel: true}, true
	}
	s, ok := scrollKey(s, ev)
	return s, Effect{}, ok
}

// scrollKey moves the transcript: PgUp/PgDn by a page less two rows, Ctrl+Home to the top, Ctrl+End back to
// following the end. ok is false for other keys.
func scrollKey(s State, ev Event) (State, bool) {
	areaH := chatAreaH(s)
	total := len(transcriptRows(s, s.W))
	bottom := max(total-areaH, 0)
	if s.Follow {
		s.Top = bottom
	}
	switch {
	case ev.Key == KeyPgUp && ev.Mod == 0:
		s.Top, s.Follow = max(s.Top-max(areaH-2, 1), 0), false
	case ev.Key == KeyPgDn && ev.Mod == 0:
		s.Top += max(areaH-2, 1)
	case ev.Key == KeyHome && ev.Mod == ModCtrl:
		s.Top, s.Follow = 0, false
	case ev.Key == KeyEnd && ev.Mod == ModCtrl:
		s.Top = bottom
	default:
		return s, false
	}
	if bottom == 0 || s.Top >= bottom && (ev.Key == KeyPgDn || ev.Key == KeyEnd) { // all of it fits: follow
		s.Top, s.Follow, s.NewBelow = bottom, true, false
	}
	return s, true
}

// drawMessages draws transcript rows [Top, Top+areaH), or the last areaH when following, bottom-anchored
// when they do not fill the area.
func drawMessages(f *Frame, s State, areaH int) {
	if areaH <= 0 {
		return
	}
	rows := transcriptRows(s, s.W)
	start := max(len(rows)-areaH, 0)
	if !s.Follow {
		start = min(s.Top, start)
	}
	end := min(start+areaH, len(rows))
	y := max(areaH-(end-start), 0)
	for _, row := range rows[start:end] {
		x := 1
		for _, sp := range row {
			st := sp.St
			if st.BG == 0 {
				st.BG = colBG
			}
			x = f.Text(x, y, sp.Text, st)
		}
		y++
	}
}
