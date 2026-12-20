package tui

import "strings"

// mdTable renders a table: the header, a ─ rule, then the rows, columns padded to their widest cell.
// A table wider than w shrinks its widest column first, cutting its cells with "…".
func mdTable(lines []string, i, w int) ([]mdLine, int) {
	rows := [][]string{tableCells(lines[i])}
	j := i + 2
	for ; j < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[j]), "|"); j++ {
		rows = append(rows, tableCells(lines[j]))
	}
	widths := fitColumns(columnWidths(rows), w)
	out := make([]mdLine, 0, len(rows)+1)
	for r, cells := range rows {
		out = append(out, tableRow(cells, widths, r == 0))
		if r == 0 {
			out = append(out, tableRule(widths))
		}
	}
	return out, j
}

func tableCells(l string) []string {
	t := strings.Trim(strings.TrimSpace(l), "|")
	cells := strings.Split(t, "|")
	for k := range cells {
		cells[k] = strings.TrimSpace(cells[k])
	}
	return cells
}

func isTableSep(l string) bool {
	t := strings.TrimSpace(l)
	return strings.HasPrefix(t, "|") && strings.Contains(t, "-") && strings.Trim(t, "|-: ") == ""
}

func columnWidths(rows [][]string) []int {
	var ws []int
	for _, cells := range rows {
		for k, c := range cells {
			if k == len(ws) {
				ws = append(ws, 0)
			}
			ws[k] = max(ws[k], strWidth(c))
		}
	}
	return ws
}

// fitColumns shrinks the widest column, one column at a time, until the table and its " │ " fit w.
func fitColumns(ws []int, w int) []int {
	total := 3 * (len(ws) - 1)
	for _, x := range ws {
		total += x
	}
	for total > w {
		k := 0
		for i, x := range ws {
			if x > ws[k] {
				k = i
			}
		}
		if ws[k] <= 1 {
			break
		}
		ws[k]--
		total--
	}
	return ws
}

func tableRow(cells []string, ws []int, header bool) mdLine {
	st := Style{FG: colWhite, Bold: header}
	row := make(mdLine, 0, 2*len(ws))
	for k, cw := range ws {
		c := ""
		if k < len(cells) {
			c = ellipsis(cells[k], cw)
		}
		if k > 0 {
			row = append(row, span{Text: " │ ", St: stGray})
		}
		row = append(row, span{Text: c + strings.Repeat(" ", cw-strWidth(c)), St: st})
	}
	return row
}

func tableRule(ws []int) mdLine {
	parts := make([]string, len(ws))
	for k, cw := range ws {
		parts[k] = strings.Repeat("─", cw)
	}
	return mdLine{{Text: strings.Join(parts, "─┼─"), St: stGray}}
}
