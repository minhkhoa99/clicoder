package tui

import "strings"

// wrapInput wraps buf into rows of at most w columns, breaking at "\n" and between clusters.
// It always returns at least one row.
func wrapInput(buf []rune, w int) []line {
	w = max(w, 1)
	var ls []line
	start, col := 0, 0
	for i := 0; i < len(buf); {
		if buf[i] == '\n' {
			ls = append(ls, line{start, i})
			start, col, i = i+1, 0, i+1
			continue
		}
		cw := clusterWidth(buf, i)
		if col+cw > w && i > start {
			ls = append(ls, line{start, i})
			start, col = i, 0
		}
		col += cw
		i = clusterEnd(buf, i)
	}
	return append(ls, line{start, len(buf)})
}

// cursorRC is the row and column of rune offset cur in the wrapped rows.
func cursorRC(ls []line, buf []rune, cur int) (row, col int) {
	for i, l := range ls {
		if l.Start <= cur {
			row = i
		}
	}
	end := min(max(cur, ls[row].Start), len(buf))
	return row, strWidth(string(buf[ls[row].Start:end]))
}

// wrapWords wraps s at spaces into rows of at most w columns; a longer word is broken.
func wrapWords(s string, w int) []string {
	w = max(w, 1)
	var out []string
	for _, para := range strings.Split(s, "\n") {
		cur := ""
		for _, word := range strings.Fields(para) {
			switch {
			case cur == "":
				cur = word
			case strWidth(cur)+1+strWidth(word) <= w:
				cur += " " + word
			default:
				out = append(out, breakWidth(cur, w)...)
				cur = word
			}
		}
		out = append(out, breakWidth(cur, w)...)
	}
	return out
}

// breakWidth cuts s into pieces of at most w columns; "" stays one empty row.
func breakWidth(s string, w int) []string {
	rs := []rune(s)
	var out []string
	for _, l := range wrapInput(rs, w) {
		out = append(out, string(rs[l.Start:l.End]))
	}
	return out
}
