package tui

import (
	"fmt"
	"math"
	"strconv"
	"time"
)

const quitHint = "ctrl+c again to exit"

// View draws the state: the welcome screen until the first message, then the chat.
func View(s State, now time.Time) *Frame {
	f := NewFrame(s.W, s.H)
	for i := range f.Cells {
		f.Cells[i].St = Style{BG: colBG}
	}
	if len(s.Log) == 0 && !s.Busy { // /clear during a turn keeps the chat, with its ask row and hint
		welcome(f, s, now)
	} else {
		chat(f, s, now)
	}
	switch {
	case s.Help:
		backdrop(f)
		drawHelp(f, s)
	case s.Pop.Kind == PopPalette:
		backdrop(f)
		drawPalette(f, s)
	}
	if f.CX < 0 || f.CY < 0 || f.CX >= f.W || f.CY >= f.H {
		f.CX = -1
	}
	return f
}

// backdrop dims everything drawn so far, so a dialog on top stands out.
func backdrop(f *Frame) {
	for i := range f.Cells {
		f.Cells[i].St = Style{FG: colBackdrop, BG: colBG}
	}
}

// statusText is "<tokens> tok · $<cost> · ctx N% · cache N%"; the cost part only when it is known.
func statusText(st Status) string {
	s := tokens(st.Tokens) + " tok"
	if st.HasCost {
		s += fmt.Sprintf(" · $%.3f", st.Cost)
	}
	return s + " · ctx " + pct(st.Ctx) + " · cache " + pct(st.Cache)
}

// tokens prints n, or n/1000 with one decimal and "k" from 1000 up.
func tokens(n int) string {
	if n < 1000 {
		return strconv.Itoa(n)
	}
	return strconv.FormatFloat(float64(n)/1000, 'f', 1, 64) + "k"
}

// pct prints a 0..1 ratio as a whole percent.
func pct(x float64) string { return strconv.Itoa(int(math.Round(x*100))) + "%" }
