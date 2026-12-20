package tui

import (
	"strings"
	"testing"
)

func lineText(l mdLine) string {
	var b strings.Builder
	for _, sp := range l {
		b.WriteString(sp.Text)
	}
	return b.String()
}

func texts(ls []mdLine) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = strings.TrimRight(lineText(l), " ")
	}
	return out
}

// spanOf is the span holding s in l.
func spanOf(t *testing.T, l mdLine, s string) span {
	t.Helper()
	for _, sp := range l {
		if strings.Contains(sp.Text, s) {
			return sp
		}
	}
	t.Fatalf("no span with %q in %q", s, lineText(l))
	return span{}
}

func TestMDHeading(t *testing.T) {
	ls := renderMarkdown("# Title\n## Sub", 40, false)
	if got := texts(ls); got[0] != "Title" || got[1] != "Sub" {
		t.Fatal(got)
	}
	if sp := spanOf(t, ls[0], "Title"); !sp.St.Bold || sp.St.FG != colWhite {
		t.Fatal(sp.St)
	}
}

func TestMDInline(t *testing.T) {
	ls := renderMarkdown("a **b** *c* `d` [e](u) 2*3*4", 80, false)
	if got := texts(ls)[0]; got != "a b c d e u 2*3*4" {
		t.Fatalf("%q", got)
	}
	l := ls[0]
	if !spanOf(t, l, "b").St.Bold || !spanOf(t, l, "c").St.Italic || spanOf(t, l, "d").St.BG != colInlineCode {
		t.Fatal(l)
	}
	if e := spanOf(t, l, "e"); !e.St.Underline || spanOf(t, l, "u").St.FG != colGray {
		t.Fatal(l)
	}
	if spanOf(t, l, "2*3*4").St.Italic {
		t.Fatal("a lone * between digits is text")
	}
}

func TestMDFence(t *testing.T) {
	ls := renderMarkdown("x\n```go\nfunc f() { return 1234567890 }\n```\ny", 20, false)
	got := texts(ls)
	if got[0] != "x" || got[1] != "go" || !strings.HasSuffix(got[2], "…") || got[3] != "y" {
		t.Fatalf("%q", got)
	}
	for _, i := range []int{1, 2} {
		if strWidth(lineText(ls[i])) != 20 || ls[i][len(ls[i])-1].St.BG != colCodeBlock {
			t.Fatalf("row %d: code rows fill the width on the code background: %q", i, lineText(ls[i]))
		}
	}
}

func TestMDUnclosedFence(t *testing.T) {
	ls := renderMarkdown("```go\nx := 1\ny := 2\nz :=", 30, true)
	got := texts(ls)
	if len(got) != 4 || got[1] != "x := 1" || got[3] != "z :=" {
		t.Fatalf("%q", got)
	}
	if ls[2][0].St.BG != colCodeBlock {
		t.Fatal("complete lines of an open fence are code")
	}
	if len(ls[3]) != 1 || ls[3][0].St.BG == colCodeBlock {
		t.Fatal("the streaming tail is one raw span")
	}
}

func TestMDList(t *testing.T) {
	ls := renderMarkdown("- one two three four\n  - nested\n1. first", 14, false)
	want := []string{"• one two", "  three four", "  • nested", "1. first"}
	if got := texts(ls); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("%q", got)
	}
}

func TestMDQuote(t *testing.T) {
	ls := renderMarkdown("> quoted", 20, false)
	if texts(ls)[0] != "│ quoted" || !spanOf(t, ls[0], "quoted").St.Italic || spanOf(t, ls[0], "│").St.FG != colGray {
		t.Fatal(ls)
	}
}

func TestMDRule(t *testing.T) {
	ls := renderMarkdown("a\n\n---\n\nb", 5, false)
	if got := texts(ls); strings.Join(got, "|") != "a||─────||b" {
		t.Fatalf("%q", got)
	}
}

func TestMDTable(t *testing.T) {
	src := "| name | size |\n|---|---|\n| a.go | 12 |\n| longer.go | 3 |"
	got := texts(renderMarkdown(src, 40, false))
	want := []string{"name      │ size", "──────────┼─────", "a.go      │ 12", "longer.go │ 3"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("%q", got)
	}
	got = texts(renderMarkdown(src, 10, false))
	if strWidth(got[3]) > 10 || !strings.Contains(got[3], "…") {
		t.Fatalf("a table wider than w shrinks its widest column: %q", got)
	}
}

func TestMDWrapVietnamese(t *testing.T) {
	ls := renderMarkdown("Tiếng Việt có dấu rất đẹp", 10, false)
	for _, l := range ls {
		if strWidth(lineText(l)) > 10 {
			t.Fatalf("%q", texts(ls))
		}
	}
	if strings.Join(texts(ls), " ") != "Tiếng Việt có dấu rất đẹp" {
		t.Fatalf("%q", texts(ls))
	}
}

func TestMDParagraphJoins(t *testing.T) {
	if got := texts(renderMarkdown("one\ntwo\n\nthree", 40, false)); strings.Join(got, "|") != "one two||three" {
		t.Fatalf("%q", got)
	}
}
