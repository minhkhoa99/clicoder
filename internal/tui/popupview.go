package tui

import "slices"

// drawPopups draws the open popup for the input box at r; space is how many rows fit above the box.
func drawPopups(f *Frame, s State, r rect, space int) {
	if s.Pop.Kind != PopNone && !s.Pop.dialog() { // a dialog is drawn by View over a backdrop
		drawPopup(f, s.Pop, r, space)
	}
}

// drawPopup draws p's visible items in the rows just above r.Y: name column, gray description,
// the selected row on light orange, a scrollbar in the last column when not all items fit.
func drawPopup(f *Frame, p Popup, r rect, maxRows int) {
	n := min(len(p.Items), popupRows, maxRows)
	if n <= 0 || r.W < 4 {
		return
	}
	top := min(max(p.Top, p.Sel-n+1), len(p.Items)-n)
	vis := p.Items[top : top+n]
	nameW := 0
	for _, it := range vis {
		nameW = max(nameW, strWidth(itemLabel(it))+2)
	}
	nameW = min(nameW, r.W/2)
	if !slices.ContainsFunc(vis, func(it Item) bool { return it.Desc != "" }) {
		nameW = r.W - 2 // no descriptions (files): the name gets the row
	}
	y0 := r.Y - n
	for i, it := range vis {
		st, desc := box(colWhite), box(colGray)
		if it.Kind == ItemNoKey {
			st = desc
		}
		if top+i == p.Sel {
			st = Style{FG: colBlack, BG: colSelBG}
			desc = st
		}
		y := y0 + i
		f.Fill(r.X, y, r.W, st)
		f.Text(r.X+1, y, fitLabel(it, nameW-1), st)
		f.Text(r.X+1+nameW, y, ellipsis(it.Desc, r.W-nameW-3), desc)
	}
	if len(p.Items) > n {
		thumb := top * (n - 1) / (len(p.Items) - n)
		st := box(colGray)
		if top+thumb == p.Sel {
			st = Style{FG: colBlack, BG: colSelBG}
		}
		f.Text(r.X+r.W-1, y0+thumb, "┃", st)
	}
}

// fitLabel cuts the label to w columns: a path keeps its end, which tells files apart.
func fitLabel(it Item, w int) string {
	if it.Kind == ItemFile {
		return clipLeft(itemLabel(it), w)
	}
	return ellipsis(itemLabel(it), w)
}

// itemLabel is the name as typed: "/name" for commands, "@path" for files.
func itemLabel(it Item) string {
	switch it.Kind {
	case ItemBuiltin, ItemCustom:
		return "/" + it.Name
	case ItemFile:
		return "@" + it.Name
	}
	return it.Name
}

// drawPalette draws the Ctrl+P palette: a centered box with "> query" on top and the list below.
func drawPalette(f *Frame, s State) {
	f.CX = -1 // the cursor goes to the query, or nowhere when the box does not fit
	w := min(60, s.W-4)
	n := min(len(s.Pop.Items), popupRows, s.H-3)
	if w < 4 || n < 0 {
		return
	}
	x, y := (s.W-w)/2, max((s.H-popupRows-1)/2, 0) // where a full list is centered: no jump while filtering
	f.Fill(x, y, w, box(0))
	end := f.Text(x+1, y, ellipsis("> "+s.Pop.Query, w-2), box(colWhite))
	f.CX, f.CY = end, y
	drawPopup(f, s.Pop, rect{x, y + 1 + n, w}, n)
}

// ellipsis cuts s to w columns, ending in "…" when it was cut.
func ellipsis(s string, w int) string {
	if strWidth(s) <= w {
		return s
	}
	if w <= 0 {
		return ""
	}
	return clip(s, w-1) + "…"
}
