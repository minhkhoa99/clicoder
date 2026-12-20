package tui

import (
	"strconv"
	"strings"
)

// The palette (spec §5).
var (
	colBG      = rgb(0x0a0a0a)
	colInputBG = rgb(0x1e1e1e)
	colGray    = rgb(0x808080)
	colWhite   = rgb(0xeeeeee)
	colBlue    = rgb(0x5c9cf5)
	colOrange  = rgb(0xf5a742)
	colSelBG   = rgb(0xfab283)
	colGreen   = rgb(0x7fd88f)
	colRed     = rgb(0xe06c75)
)

// rgb is the color 0xRRGGBB.
func rgb(hex uint32) Color { return Color(1<<24 | hex&0xffffff) }

// colorMode picks 24-bit color on Windows (conhost and Windows Terminal both take it) and when
// the terminal says so; 256 colors otherwise.
func colorMode(goos string, getenv func(string) string) ColorMode {
	ct := getenv("COLORTERM")
	if goos == "windows" || ct == "truecolor" || ct == "24bit" || getenv("WT_SESSION") != "" {
		return ColorTrue
	}
	return Color256
}

// sgr is the escape sequence that sets st from scratch.
func sgr(st Style, m ColorMode) string {
	parts := []string{"0"}
	for _, a := range []struct {
		on   bool
		code string
	}{{st.Bold, "1"}, {st.Dim, "2"}, {st.Italic, "3"}, {st.Underline, "4"}} {
		if a.on {
			parts = append(parts, a.code)
		}
	}
	if st.FG != 0 {
		parts = append(parts, colorCode("38", st.FG, m))
	}
	if st.BG != 0 {
		parts = append(parts, colorCode("48", st.BG, m))
	}
	return "\x1b[" + strings.Join(parts, ";") + "m"
}

// colorCode is "38;2;r;g;b" (or 48) in 24-bit mode, "38;5;n" in 256-color mode.
func colorCode(lead string, c Color, m ColorMode) string {
	r, g, b := int(c>>16&0xff), int(c>>8&0xff), int(c&0xff)
	if m == ColorTrue {
		return lead + ";2;" + strconv.Itoa(r) + ";" + strconv.Itoa(g) + ";" + strconv.Itoa(b)
	}
	return lead + ";5;" + strconv.Itoa(to256(r, g, b))
}

// to256 is the nearest xterm-256 color: the gray ramp for grays, else the 6×6×6 cube.
func to256(r, g, b int) int {
	if r == g && g == b {
		switch {
		case r < 8:
			return 16
		case r > 248:
			return 231
		}
		return 232 + (r-8)*24/247
	}
	q := func(v int) int {
		if v < 48 {
			return 0
		}
		if v < 115 {
			return 1
		}
		return (v - 35) / 40
	}
	return 16 + 36*q(r) + 6*q(g) + q(b)
}
