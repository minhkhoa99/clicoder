package tui

import "clicoder/internal/model"

const (
	maxInputRows     = 6
	placeholder      = `Ask anything... "What is the tech stack of this project?"`
	shortPlaceholder = "Ask anything..."
)

// inputRows is the text rows the input shows at box width w: 1–6, then it scrolls.
func inputRows(s State, w int) int { return min(len(wrapInput(s.Input.Buf, w-3)), maxInputRows) }

// drawInput draws the input box: the bar in column 0, text from column 2 with 1 column to spare on the
// right, b.Pad blank rows above and below, then a blank row and the agent row. The frame cursor goes in it.
func drawInput(f *Frame, s State, b boxSpec) {
	x, w := b.X, b.W
	buf := s.Input.Buf
	ls := wrapInput(buf, w-3)
	crow, ccol := cursorRC(ls, buf, s.Input.Cur)
	first := max(0, crow-(b.Rows-1))
	for i := range 2*b.Pad + b.Rows + 2 {
		f.Fill(x, b.Y+i, w, box(0))
		f.Text(x, b.Y+i, "┃", box(barColor(s.Mode)))
	}
	y := b.Y + b.Pad
	if len(buf) == 0 {
		f.Text(x+2, y, placeholderFor(s, w-3), box(colGray))
	}
	for i := range min(b.Rows, len(ls)-first) {
		l := ls[first+i]
		f.Text(x+2, y+i, string(buf[l.Start:l.End]), box(colWhite))
	}
	agentRow(f, s, rect{x + 2, y + b.Rows + 1, w - 3})
	f.CX, f.CY = x+2+ccol, y+crow-first
}

// placeholderFor is the placeholder that fits w columns whole, else the short one.
func placeholderFor(s State, w int) string {
	if s.Connect != nil {
		return clip(connectWhat(*s.Connect), w) // the dialog's question, not a chat prompt
	}
	if s.Ask != nil && s.Ask.Reasoning {
		return clip("why deny? the model reads this. enter sends, esc goes back", w)
	}
	if strWidth(placeholder) <= w {
		return placeholder
	}
	return clip(shortPlaceholder, w)
}

// agentRow draws "<Agent>  <model>  <provider>" and the mode label at the right of the row r. The
// agent and the mode are never cut: the provider goes first, then the model is cut with "…".
func agentRow(f *Frame, s State, r rect) {
	x, y := r.X, r.Y
	label, fg := modeLabel(s.Mode)
	end := r.X + r.W - strWidth(label)
	f.Text(end, y, label, box(fg))
	x = f.Text(x, y, s.Agent, Style{FG: barColor(s.Mode), BG: colInputBG, Bold: true})
	room := end - 2 - (x + 2) // two spaces before the model and before the label
	if strWidth(s.Model)+2+strWidth(s.Provider) <= room {
		x = f.Text(x, y, "  "+s.Model, box(colWhite))
		f.Text(x, y, "  "+s.Provider, box(colGray))
		return
	}
	f.Text(x, y, "  "+ellipsis(s.Model, room), box(colWhite))
}

// modeLabel is the mode's name and color.
func modeLabel(m model.PermMode) (string, Color) {
	switch m {
	case model.PermAsk:
		return "ask", colGray
	case model.PermPlan:
		return "plan", colOrange
	case model.PermBypass:
		return "bypass", colRed
	}
	return "auto-edit", colPurple
}

// barColor colors the box border and the agent name: plan orange, bypass red, else blue.
func barColor(m model.PermMode) Color {
	switch m {
	case model.PermPlan:
		return colOrange
	case model.PermBypass:
		return colRed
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
