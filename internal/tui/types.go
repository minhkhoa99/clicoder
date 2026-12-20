// Package tui is the full-screen terminal UI: raw mode, input decoding, view state, layout and paint.
package tui

import "bytes"

// Color is 0 for the terminal default, otherwise 1<<24 | 0xRRGGBB.
type Color uint32

// Style is how a cell is drawn.
type Style struct {
	FG, BG                       Color
	Bold, Dim, Italic, Underline bool
}

// Cell is one terminal column. Ch "" is the right half of a wide cell; " " is blank.
type Cell struct {
	Ch string
	St Style
}

// Frame is one full screen of cells. CX < 0 hides the cursor.
type Frame struct {
	W, H   int
	Cells  []Cell
	CX, CY int
}

// painter accumulates the bytes of one Paint call and the style the terminal has now.
type painter struct {
	b      bytes.Buffer
	mode   ColorMode
	pen    Style
	penSet bool
}
