package tui

import "strings"

// NewFrame is a blank w×h frame with the cursor hidden.
func NewFrame(w, h int) *Frame {
	w, h = max(w, 0), max(h, 0)
	f := &Frame{W: w, H: h, Cells: make([]Cell, w*h), CX: -1}
	for i := range f.Cells {
		f.Cells[i].Ch = " "
	}
	return f
}

// Text writes s at (x, y) and returns the next x. Text past the right edge is dropped; a wide
// cluster that does not fit leaves a blank. Control runes are drawn as blanks.
func (f *Frame) Text(x, y int, s string, st Style) int {
	if y < 0 || y >= f.H {
		return x
	}
	rs := []rune(s)
	for i := 0; i < len(rs); {
		e := clusterEnd(rs, i)
		ch := string(rs[i:e])
		switch {
		case rs[i] < 0x20 || rs[i] >= 0x7f && rs[i] < 0xa0: // C0, DEL and C1: some terminals act on C1
			ch = " "
		case runeWidth(rs[i]) == 0:
			ch = " " + ch // a mark with no base: give it one, as clusterWidth counts it
		}
		if !f.cluster(x, y, Cell{Ch: ch, St: st}, clusterWidth(rs, i)) {
			return f.W
		}
		x, i = x+clusterWidth(rs, i), e
	}
	return x
}

// cluster draws cell c holding one cluster of width cw at (x, y); false when it does not fit (a blank is left).
func (f *Frame) cluster(x, y int, c Cell, cw int) bool {
	if x+cw > f.W {
		if x >= 0 && x < f.W {
			f.put(x, y, Cell{Ch: " ", St: c.St})
		}
		return false
	}
	if x >= 0 {
		f.put(x, y, c)
		if cw == 2 {
			f.put(x+1, y, Cell{Ch: "", St: c.St})
		}
	}
	return true
}

// Right writes s so that it ends just before column end.
func (f *Frame) Right(end, y int, s string, st Style) {
	f.Text(end-strWidth(s), y, s, st)
}

// Fill blanks w cells from (x, y) with style st.
func (f *Frame) Fill(x, y, w int, st Style) {
	if y < 0 || y >= f.H {
		return
	}
	for c := max(x, 0); c < min(x+w, f.W); c++ {
		f.put(c, y, Cell{Ch: " ", St: st})
	}
}

// put sets one cell and keeps wide cells whole: overwriting either half blanks the other.
func (f *Frame) put(x, y int, c Cell) {
	i := y*f.W + x
	old := f.Cells[i]
	if old.Ch == "" && c.Ch != "" && x > 0 {
		f.Cells[i-1].Ch = " "
	}
	if x+1 < f.W && f.Cells[i+1].Ch == "" && old.Ch != "" {
		f.Cells[i+1].Ch = " "
	}
	f.Cells[i] = c
}

// String is the frame as plain text: one line per row, right-trimmed.
func (f *Frame) String() string {
	rows := make([]string, f.H)
	for y := range f.H {
		var b strings.Builder
		for _, c := range f.Cells[y*f.W : (y+1)*f.W] {
			b.WriteString(c.Ch)
		}
		rows[y] = strings.TrimRight(b.String(), " ")
	}
	return strings.Join(rows, "\n")
}
