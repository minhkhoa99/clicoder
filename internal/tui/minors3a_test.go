package tui

import (
	"strings"
	"testing"
)

func TestScrollDuringAsk(t *testing.T) {
	s := longAI(100)
	s.Busy = true
	s = OnAgent(s, askEv(), t0)
	if s, _ = press(s, KeyPgUp, 0); s.Follow || s.Ask == nil {
		t.Fatal("PgUp scrolls while an ask waits, and keeps the ask")
	}
}

func TestSubmitClearsNewBelow(t *testing.T) {
	s := longAI(100)
	s.Follow, s.NewBelow = false, true
	if s, _ = enter(s, "next"); s.NewBelow || !s.Follow {
		t.Fatal("a sent message follows the end with nothing pending below")
	}
}

func TestPgUpShortTranscript(t *testing.T) {
	s := longAI(3)
	if s, _ = press(s, KeyPgUp, 0); !s.Follow {
		t.Fatal("nothing to scroll: keep following")
	}
}

func TestMDLinkBrackets(t *testing.T) {
	ls := renderMarkdown("use list[0] or see [the docs](http://d) ok", 80, false)
	if got := texts(ls)[0]; got != "use list[0] or see the docs http://d ok" {
		t.Fatalf("%q", got)
	}
	if spanOf(t, ls[0], "list[0]").St.Underline || !spanOf(t, ls[0], "the docs").St.Underline {
		t.Fatal(ls[0])
	}
	if got := texts(renderMarkdown("- [ ] todo see [x](y)", 80, false))[0]; got != "• [ ] todo see x y" {
		t.Fatalf("%q", got)
	}
}

func TestMDNestedEmphasis(t *testing.T) {
	l := renderMarkdown("*Note: **important** thing*", 80, false)[0]
	if lineText(l) != "Note: important thing" {
		t.Fatalf("%q", lineText(l))
	}
	if st := spanOf(t, l, "important").St; !st.Bold || !st.Italic || !spanOf(t, l, "thing").St.Italic {
		t.Fatal(l)
	}
	l = renderMarkdown("a __b__ c", 80, false)[0]
	if lineText(l) != "a b c" || !spanOf(t, l, "b").St.Bold {
		t.Fatal(l)
	}
}

func TestMDTableCells(t *testing.T) {
	ls := renderMarkdown("| flag | note |\n|---|---|\n| `--yes` | a \\| b |", 40, false)
	got := texts(ls)
	if got[2] != "--yes │ a | b" || spanOf(t, ls[2], "--yes").St.BG != colInlineCode {
		t.Fatalf("%q", got)
	}
	got = texts(renderMarkdown("a | b\n---|---\n1 | 2", 40, false))
	if strings.Join(got, "|") != "a │ b|──┼──|1 │ 2" {
		t.Fatalf("%q", got)
	}
}

func TestHighlightApostrophe(t *testing.T) {
	cases := []struct {
		lang, line string
		col        int
		fg         Color
	}{
		{"html", "<p>Don't stop</p>", 7, colWhite},
		{"yaml", "a: don't", 7, colWhite},
		{"go", "x := 'a'", 5, colGreen},
		{"html", `<a href='x'>`, 8, colGreen},
	}
	for _, c := range cases {
		if got := colorAt(t, highlightLines(c.lang, []string{c.line})[0], c.col).FG; got != c.fg {
			t.Errorf("%s %q col %d: %v", c.lang, c.line, c.col, got)
		}
	}
}
