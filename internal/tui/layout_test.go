package tui

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var updateSnaps = flag.Bool("update", false, "rewrite the testdata/home_*.txt snapshots")

var homeSizes = [][2]int{{167, 26}, {120, 30}, {80, 24}, {60, 20}, {40, 15}, {30, 10}}

const notice = "/connect is not available yet (phase 3)"

func homeAt(w, h int) State {
	s := st()
	s.W, s.H = w, h
	return s
}

// snapshot is the frame's text, trailing blanks cut.
func snapshot(f *Frame) string {
	rows := strings.Split(f.String(), "\n")
	for i, r := range rows {
		rows[i] = strings.TrimRight(r, " ")
	}
	return strings.Join(rows, "\n") + "\n"
}

func TestHomeSnapshots(t *testing.T) {
	for _, wh := range homeSizes {
		s := homeAt(wh[0], wh[1])
		s.Notice, s.NoticeAt = notice, t0
		got := snapshot(View(s, t0))
		path := filepath.Join("testdata", fmt.Sprintf("home_%dx%d.txt", wh[0], wh[1]))
		if *updateSnaps {
			must(t, os.MkdirAll("testdata", 0o755))
			must(t, os.WriteFile(path, []byte(got), 0o644))
			continue
		}
		want, err := os.ReadFile(path)
		must(t, err)
		if got != string(want) {
			t.Errorf("%s changed (go test -run HomeSnapshots -update):\n%s", path, got)
		}
	}
}

// boxRows are the rows of the input box: those with the box background.
func boxRows(f *Frame) (top, bottom, left, right int) {
	top, left = -1, -1
	for y := range f.H {
		for x := range f.W {
			if cell(f, x, y).St.BG != colInputBG {
				continue
			}
			if top < 0 {
				top, left = y, x
			}
			bottom, right = y, max(right, x)
		}
	}
	return top, bottom, left, right
}

// inkSpan is the first and last column of row y that is not blank.
func inkSpan(f *Frame, y int) (int, int) {
	l, r := -1, -1
	for x := range f.W {
		if c := cell(f, x, y); c.Ch != " " && c.Ch != "" {
			if l < 0 {
				l = x
			}
			r = x
		}
	}
	return l, r
}

func TestHomeCentered(t *testing.T) {
	for _, wh := range homeSizes {
		w, h := wh[0], wh[1]
		f := View(homeAt(w, h), t0)
		top, bottom, left, right := boxRows(f)
		wantW := min(max(w-4, 30), 76)
		if w < 36 {
			wantW = w - 2
		}
		if right-left+1 != wantW || abs(left-(w-1-right)) > 1 {
			t.Errorf("%dx%d: box [%d,%d], want width %d centered", w, h, left, right, wantW)
		}
		if bottom >= h-1 {
			t.Errorf("%dx%d: the box reaches the cwd row", w, h)
		}
		if top > 0 && h >= 14 {
			if y := logoRow(f); y < 0 {
				t.Errorf("%dx%d: no logo", w, h)
			} else if l, r := inkSpan(f, y); abs(l-(w-1-r)) > 1 {
				t.Errorf("%dx%d: logo [%d,%d] not centered", w, h, l, r)
			}
		}
	}
}

func logoRow(f *Frame) int {
	if y := rowOf(f, "▄▀▀"); y >= 0 {
		return y
	}
	return rowOf(f, "CLICODER")
}

func TestHomeLogoBySize(t *testing.T) {
	cases := []struct {
		w, h  int
		block bool
		word  bool
	}{
		{80, 24, true, false},
		{50, 24, true, false},
		{49, 24, false, true},
		{36, 24, false, true},
		{35, 24, false, false},
		{80, 13, false, false},
		{80, 14, true, false},
	}
	for _, c := range cases {
		f := View(homeAt(c.w, c.h), t0)
		if (rowOf(f, "▄▀▀") >= 0) != c.block || (rowOf(f, "CLICODER") >= 0) != c.word {
			t.Errorf("%dx%d: block %v word %v\n%s", c.w, c.h, c.block, c.word, f)
		}
	}
	for _, r := range logoRows {
		if strWidth(r) != logoWidth {
			t.Fatalf("logo row %q is %d wide, not %d", r, strWidth(r), logoWidth)
		}
	}
}

func TestHomeBoxPadding(t *testing.T) {
	f := View(homeAt(80, 24), t0)
	top, bottom, left, _ := boxRows(f)
	text := rowOf(f, "Ask anything")
	model := rowOf(f, "Build  claude")
	if text != top+1 || model != bottom-1 || model-text != 2 {
		t.Fatalf("padding: box %d..%d text %d model %d\n%s", top, bottom, text, model, f)
	}
	if colOf(f, text, "Ask") != left+2 || cell(f, left, text).Ch != "┃" || cell(f, left, top).Ch != "┃" {
		t.Fatal("text starts 2 columns in, the bar runs the full box")
	}
	f = View(homeAt(80, 19), t0)
	top, bottom, _, _ = boxRows(f)
	if rowOf(f, "Ask anything") != top || rowOf(f, "Build  claude") != bottom {
		t.Fatalf("under 20 rows the box has no padding\n%s", f)
	}
}

func TestHomeNoticeRow(t *testing.T) {
	for _, wh := range homeSizes {
		w, h := wh[0], wh[1]
		s := homeAt(w, h)
		bare := View(s, t0)
		s.Notice, s.NoticeAt = notice, t0
		f := View(s, t0)
		_, bottom, left, right := boxRows(f)
		y := rowOf(f, notice[:12])
		gap := 1
		if h < 20 {
			gap = 0
		}
		if y != bottom+1+gap || colOf(f, y, notice[:12]) != left+2 {
			t.Errorf("%dx%d: notice at row %d col %d, box bottom %d left %d", w, h, y, colOf(f, y, notice[:12]), bottom, left)
		}
		if _, r := inkSpan(f, y); r > right {
			t.Errorf("%dx%d: notice ends at %d, past the box (%d)", w, h, r, right)
		}
		for row := range h {
			if row != y && strings.Split(f.String(), "\n")[row] != strings.Split(bare.String(), "\n")[row] {
				t.Errorf("%dx%d: showing the notice moved row %d", w, h, row)
			}
		}
	}
}

func TestNoticeHidesAfter3s(t *testing.T) {
	s := homeAt(80, 24)
	s, _ = enter(s, "/zz")
	if s.NoticeAt != t0 || rowOf(View(s, t0.Add(2900*time.Millisecond)), "unknown command") < 0 {
		t.Fatal("notice shown and stamped", s.NoticeAt)
	}
	if rowOf(View(s, t0.Add(3*time.Second)), "unknown command") >= 0 {
		t.Fatal("notice hidden after 3s")
	}
	later := t0.Add(10 * time.Second)
	s, _ = Update(s, Event{Key: KeyEnter}, later) // the same notice again
	if s.NoticeAt != later {
		t.Fatal("a repeated notice is stamped again", s.NoticeAt)
	}
	s, _ = Update(s, Event{Key: KeyResize, W: 90, H: 24}, later.Add(time.Second))
	if s.NoticeAt != later {
		t.Fatal("a resize keeps the notice's clock")
	}
}

func TestHomeNarrowTexts(t *testing.T) {
	f := View(homeAt(40, 15), t0)
	if rowOf(f, "Ask anything...") < 0 || rowOf(f, "What is") >= 0 {
		t.Fatalf("short placeholder\n%s", f)
	}
	f = View(homeAt(30, 10), t0)
	y := rowOf(f, "Build")
	row := strings.Split(f.String(), "\n")[y]
	if strings.Contains(row, "Anthropic") || !strings.Contains(row, "auto-edit") || !strings.Contains(row, "…") {
		t.Fatalf("drop the provider, cut the model, keep Build and the mode: %q", row)
	}
}

func TestHomeInputGrowsTo6(t *testing.T) {
	s := homeAt(80, 24)
	s, _ = typeIn(s, strings.Repeat("x\n", 9)+"end")
	f := View(s, t0)
	top, bottom, _, _ := boxRows(f)
	if bottom-top+1 != 1+6+1+1+1 || rowOf(f, "end") < 0 || f.CY != rowOf(f, "end") {
		t.Fatalf("6 text rows, scrolled to the cursor: box %d..%d\n%s", top, bottom, f)
	}
	s.W, s.H = 30, 10
	f = View(s, t0)
	if _, bottom, _, _ := boxRows(f); bottom >= 9 || f.CY != rowOf(f, "end") {
		t.Fatalf("a short screen shows fewer rows, never past the cwd row\n%s", f)
	}
}
