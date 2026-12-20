package tui

const (
	maxInputRows = 8
	placeholder  = `Ask anything... "What is the tech stack of this project?"`
)

// inputHeight is the box height for width w: text rows (1–8), a blank row, the agent row.
func inputHeight(s State, w int) int {
	return min(len(wrapInput(s.Input.Buf, w-3)), maxInputRows) + 2
}

// drawInput draws the input box in r and puts the frame cursor in it.
func drawInput(f *Frame, s State, r rect) {
	x, y, w := r.X, r.Y, r.W
	buf := s.Input.Buf
	ls := wrapInput(buf, w-3)
	rows := min(len(ls), maxInputRows)
	crow, ccol := cursorRC(ls, buf, s.Input.Cur)
	first := max(0, crow-(rows-1))
	for i := range rows + 2 {
		f.Fill(x, y+i, w, box(0))
		f.Text(x, y+i, "┃", box(agentColor(s.Agent)))
	}
	if len(buf) == 0 {
		f.Text(x+2, y, clip(placeholder, w-3), box(colGray))
	}
	for i := range rows {
		l := ls[first+i]
		f.Text(x+2, y+i, string(buf[l.Start:l.End]), box(colWhite))
	}
	agentRow(f, s, rect{x + 2, y + rows + 1, w - 3})
	f.CX, f.CY = x+2+ccol, y+crow-first
}

// agentRow draws "<Agent>  <model>  <provider>" clipped to the row r.
func agentRow(f *Frame, s State, r rect) {
	x, y := r.X, r.Y
	agent := Style{FG: agentColor(s.Agent), BG: colInputBG, Bold: true}
	end := x + r.W
	x = f.Text(x, y, clip(s.Agent, end-x), agent)
	x = f.Text(x, y, clip("  "+s.Model, end-x), box(colWhite))
	f.Text(x, y, clip("  "+s.Provider, end-x), box(colGray))
}

// agentColor is orange for Plan, blue otherwise.
func agentColor(agent string) Color {
	if agent == "Plan" {
		return colOrange
	}
	return colBlue
}

// box is the input box style with foreground fg.
func box(fg Color) Style { return Style{FG: fg, BG: colInputBG} }

// on is the screen style with foreground fg.
func on(fg Color) Style { return Style{FG: fg, BG: colBG} }

// clip cuts s to at most w columns.
// clipLeft shortens s to w columns from the left: "…" and the end of s, which is what tells paths apart.
func clipLeft(s string, w int) string {
	if strWidth(s) <= w {
		return s
	}
	if w <= 0 {
		return ""
	}
	rs := []rune(s)
	i, n := len(rs), 0
	for i > 0 && n+clusterWidth(rs, prevCluster(rs, i)) <= w-1 {
		i = prevCluster(rs, i)
		n += clusterWidth(rs, i)
	}
	return "…" + string(rs[i:])
}

func clip(s string, w int) string {
	if w <= 0 {
		return ""
	}
	rs := []rune(s)
	n := 0
	for i := 0; i < len(rs); {
		cw := clusterWidth(rs, i)
		if n+cw > w {
			return string(rs[:i])
		}
		n += cw
		i = clusterEnd(rs, i)
	}
	return s
}
