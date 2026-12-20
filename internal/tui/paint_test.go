package tui

import (
	"bytes"
	"strings"
	"testing"
)

func TestColorMode(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if colorMode("windows", env(nil)) != ColorTrue || colorMode("linux", env(nil)) != Color256 ||
		colorMode("linux", env(map[string]string{"COLORTERM": "truecolor"})) != ColorTrue ||
		colorMode("linux", env(map[string]string{"WT_SESSION": "x"})) != ColorTrue {
		t.Fatal()
	}
}

func TestPaintUnchanged(t *testing.T) {
	a, b := NewFrame(4, 2), NewFrame(4, 2)
	a.Text(0, 0, "hi", Style{})
	b.Text(0, 0, "hi", Style{})
	if bytes.Contains(Paint(a, b, ColorTrue), []byte("hi")) {
		t.Fatal("repainted unchanged cells")
	}
}

func TestPaintChangedCell(t *testing.T) {
	a, b := NewFrame(6, 3), NewFrame(6, 3)
	b.Text(4, 2, "z", Style{FG: rgb(0xe06c75)})
	out := string(Paint(a, b, ColorTrue))
	if !strings.Contains(out, "\x1b[3;5H") || !strings.Contains(out, "38;2;224;108;117") ||
		!strings.Contains(out, "z") {
		t.Fatalf("%q", out)
	}
}

func TestPaintFull(t *testing.T) {
	b := NewFrame(3, 2)
	b.CX = -1
	out := string(Paint(nil, b, Color256))
	if !strings.HasPrefix(out, "\x1b[?2026h") || !strings.Contains(out, "\x1b[2J") ||
		!strings.HasSuffix(out, "\x1b[?2026l") || strings.Contains(out, "\x1b[?25h") {
		t.Fatalf("%q", out)
	}
}

func TestPaintCursor(t *testing.T) {
	b := NewFrame(5, 3)
	b.CX, b.CY = 2, 1
	if out := string(Paint(nil, b, ColorTrue)); !strings.Contains(out, "\x1b[2;3H\x1b[?25h") {
		t.Fatalf("%q", out)
	}
}

func TestSGR256(t *testing.T) {
	if got := sgr(Style{FG: rgb(0xff0000), Bold: true}, Color256); got != "\x1b[0;1;38;5;196m" {
		t.Fatalf("%q", got)
	}
}

func TestTo256Grays(t *testing.T) {
	for _, c := range [][2]int{{0x80, 244}, {0xee, 255}, {0x0a, 232}, {0x00, 16}, {0xff, 231}, {0x5f, 59}} {
		if got := to256(c[0], c[0], c[0]); got != c[1] {
			t.Errorf("%#x: %d want %d", c[0], got, c[1])
		}
	}
}
