package tui

import (
	"strings"
	"testing"
)

// colorAt is the style of the rune at column i of a highlighted line.
func colorAt(t *testing.T, l []span, i int) Style {
	t.Helper()
	for _, s := range l {
		n := len([]rune(s.Text))
		if i < n {
			return s.St
		}
		i -= n
	}
	t.Fatalf("column %d past the line", i)
	return Style{}
}

func TestHighlightGo(t *testing.T) {
	src := `func f() string { return "x" } // c`
	l := highlightLines("go", []string{src})[0]
	if lineText(mdLine(l)) != src {
		t.Fatalf("%q", lineText(mdLine(l)))
	}
	at := func(sub string) Style { return colorAt(t, l, len([]rune(src[:strings.Index(src, sub)]))) }
	if at("func").FG != colPurple || at("return").FG != colPurple || at("string").FG != colBlue {
		t.Fatal(l)
	}
	if at(`"x"`).FG != colGreen || at("// c").FG != colGray || !at("// c").Italic || at("f()").FG != colWhite {
		t.Fatal(l)
	}
	if n := highlightLines("go", []string{"x := 0x1f + 2"})[0]; colorAt(t, n, 5).FG != colOrange {
		t.Fatal(n)
	}
	if l := highlightLines("go", []string{"var funcy"})[0]; colorAt(t, l, 4).FG != colWhite {
		t.Fatal("keywords match whole identifiers only")
	}
}

func TestHighlightBlockCommentSpansLines(t *testing.T) {
	ls := highlightLines("go", []string{"/* a", "b */ x", "y"})
	if colorAt(t, ls[1], 0).FG != colGray || colorAt(t, ls[1], 5).FG != colWhite || colorAt(t, ls[2], 0).FG != colWhite {
		t.Fatal(ls)
	}
}

func TestHighlightDiff(t *testing.T) {
	ls := highlightLines("diff", []string{"+a", "-b", "@@ -1 +1 @@", " c"})
	want := []Color{colGreen, colRed, colBlue, colWhite}
	for i, c := range want {
		if colorAt(t, ls[i], 0).FG != c {
			t.Errorf("line %d: %v", i, ls[i])
		}
	}
}

func TestHighlightHTML(t *testing.T) {
	l := highlightLines("html", []string{`<div class="a">`})[0]
	if colorAt(t, l, 1).FG != colPurple || colorAt(t, l, 11).FG != colGreen {
		t.Fatal(l)
	}
}

func TestHighlightUnknown(t *testing.T) {
	for _, s := range highlightLines("brainfuck", []string{`func "x" // 1`}) {
		for _, sp := range s {
			if sp.St.FG != colWhite {
				t.Fatal(s)
			}
		}
	}
}

func TestHighlightAliases(t *testing.T) {
	for _, a := range strings.Fields("go js javascript ts typescript jsx tsx py python rs rust java cs csharp " +
		"c h cpp c++ hpp json yaml yml sh bash zsh shell ps1 powershell pwsh sql html xml css diff patch") {
		if langs[a] == nil {
			t.Error(a)
		}
	}
	if langs["py"] != langs["python"] || !strings.Contains(langs["py"].Line[0], "#") {
		t.Fatal("aliases share one spec")
	}
}

func TestMDFenceHighlighted(t *testing.T) {
	ls := renderMarkdown("```go\nreturn 1\n```", 20, false)
	kw, num := colorAt(t, ls[1], 0), colorAt(t, ls[1], 7)
	if kw.FG != colPurple || num.FG != colOrange || kw.BG != colCodeBlock {
		t.Fatal(ls[1])
	}
}
