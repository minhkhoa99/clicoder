package tui

// logoRows spell "clicoder" in block letters, 3 columns a letter.
var logoRows = [3]string{
	"▄▀▀ █   ▀█▀ ▄▀▀ ▄▀▄ █▀▄ █▀▀ █▀▄",
	"█   █    █  █   █ █ █ █ █▀  █▀▄",
	"▀▀▀ ▀▀▀ ▀▀▀ ▀▀▀  ▀  ▀▀  ▀▀▀ ▀ ▀",
}

const (
	logoWidth = 31 // columns of each logo row
	logoSplit = 12 // columns of "cli" (gray); the rest, "coder", is white
)

// drawLogo draws n logo rows (3, or 1 for the plain word) centered on row top.
func drawLogo(f *Frame, top, n int) {
	switch n {
	case 3:
		x := (f.W - logoWidth) / 2
		for r, row := range logoRows {
			rs := []rune(row)
			f.Text(x+logoSplit, top+r, string(rs[logoSplit:]), on(colWhite))
			f.Text(x, top+r, string(rs[:logoSplit]), on(colGray))
		}
	case 1:
		x := (f.W - len("CLICODER")) / 2
		f.Text(f.Text(x, top, "CLI", Style{FG: colGray, BG: colBG, Bold: true}), top, "CODER",
			Style{FG: colWhite, BG: colBG, Bold: true})
	}
}
