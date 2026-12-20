package tui

import "strconv"

// Paint is the bytes that turn the screen showing prev into next: only changed cells, or the
// whole screen when prev is nil or another size. Output is wrapped in synchronized-update marks.
func Paint(prev, next *Frame, m ColorMode) []byte {
	p := &painter{mode: m}
	p.b.WriteString("\x1b[?2026h\x1b[?25l")
	full := prev == nil || prev.W != next.W || prev.H != next.H
	if full {
		p.b.WriteString("\x1b[H\x1b[2J")
	}
	for y := range next.H {
		p.row(prev, next, y, full)
	}
	p.b.WriteString("\x1b[0m")
	if next.CX >= 0 {
		p.b.WriteString(cup(next.CX, next.CY) + "\x1b[?25h")
	}
	p.b.WriteString("\x1b[?2026l")
	return p.b.Bytes()
}

// row writes the runs of row y that differ from prev (all of it when full).
func (p *painter) row(prev, next *Frame, y int, full bool) {
	base := y * next.W
	for x := 0; x < next.W; {
		if !full && prev.Cells[base+x] == next.Cells[base+x] {
			x++
			continue
		}
		p.b.WriteString(cup(x, y))
		for x < next.W && (full || prev.Cells[base+x] != next.Cells[base+x]) {
			p.cell(next.Cells[base+x])
			x++
		}
	}
}

// cell writes one cell; the right half of a wide cell is skipped, the terminal already moved past it.
func (p *painter) cell(c Cell) {
	if c.Ch == "" {
		return
	}
	if !p.penSet || p.pen != c.St {
		p.b.WriteString(sgr(c.St, p.mode))
		p.pen, p.penSet = c.St, true
	}
	p.b.WriteString(c.Ch)
}

// cup moves the cursor to column x, row y (0-based).
func cup(x, y int) string { return "\x1b[" + strconv.Itoa(y+1) + ";" + strconv.Itoa(x+1) + "H" }
