package tui

import (
	"strconv"
	"strings"
	"unicode"
)

const maxAskPreview = 12 // rows of diff or command the dialog shows

// optionText is how the dialog names choice c.
func optionText(a Ask, c int) string {
	switch {
	case c == 1:
		return "1 Allow once"
	case c == 2 && a.Edit:
		return "2 Always allow edits this session"
	case c == 2:
		return "2 Always allow " + a.Pattern + " this session"
	case a.Reasoning:
		return "3 Deny: type the reason below"
	}
	return "3 Deny  (tab: add a reason)"
}

// askPreview is what the dialog shows of the call: an edit's diff, or a command whole, control characters
// written out so the terminal never acts on them.
func askPreview(a Ask, w int) []mdLine {
	switch {
	case a.Diff != "":
		return diffRows(a.Diff, w)
	case a.Edit:
		return []mdLine{{{Text: "(no preview: the file is too large, or the change does not apply)", St: stGray}}}
	case a.Command != "":
		cmd := a.Command
		if strings.IndexFunc(cmd, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 { // also bidi, zero-width
			cmd = strconv.Quote(cmd)
		}
		var out []mdLine
		for _, l := range wrapWords(cmd, w) {
			out = append(out, mdLine{{Text: l, St: Style{FG: colWhite}}})
		}
		return out
	}
	return nil
}

// drawAsk draws the permission dialog as a panel whose last row is bottom: the call, its preview, the choices.
func drawAsk(f *Frame, a Ask, bottom, w int) {
	opts := askOptions(a)
	prev := askPreview(a, w-4)
	n := min(len(prev), maxAskPreview, max(bottom+1-len(opts)-4, 0))
	rows := 1 + n + 1 + len(opts)
	if n < len(prev) {
		rows++
	}
	y := max(bottom-rows+1, 0)
	for i := y; i <= bottom; i++ {
		f.Fill(1, i, w, box(0))
	}
	f.Text(3, y, ellipsis(strings.TrimSpace(a.Tool+" "+a.Arg), w-4), Style{FG: colWhite, BG: colInputBG, Bold: true})
	for _, l := range prev[:n] {
		y++
		x := 3
		for _, sp := range l {
			st := sp.St
			st.BG = colInputBG
			x = f.Text(x, y, sp.Text, st)
		}
	}
	if n < len(prev) {
		y++
		f.Text(3, y, "… "+strconv.Itoa(len(prev)-n)+" more", box(colGray))
	}
	y++
	for i, c := range opts {
		mark, st := "  ", box(colWhite)
		if i == a.Sel {
			mark, st = "▸ ", box(colOrange)
		}
		f.Text(3, y+1+i, ellipsis(mark+optionText(a, c), w-4), st)
	}
}
