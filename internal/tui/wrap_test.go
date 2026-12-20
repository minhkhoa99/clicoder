package tui

import (
	"slices"
	"testing"
)

func TestWrapInput(t *testing.T) {
	buf := []rune("abcde\n中中")
	ls := wrapInput(buf, 3)
	want := []line{{0, 3}, {3, 5}, {6, 7}, {7, 8}}
	if !slices.Equal(ls, want) {
		t.Fatal(ls)
	}
	if r, c := cursorRC(ls, buf, 8); r != 3 || c != 2 {
		t.Fatal(r, c)
	}
	if r, c := cursorRC(ls, buf, 5); r != 1 || c != 2 {
		t.Fatal("end of row before newline", r, c)
	}
	if len(wrapInput(nil, 5)) != 1 {
		t.Fatal("empty buffer needs one row")
	}
	if ls := wrapInput([]rune("ab\n"), 5); len(ls) != 2 || ls[1] != (line{3, 3}) {
		t.Fatal("trailing newline needs an empty row", ls)
	}
}

func TestWrapWords(t *testing.T) {
	if got := wrapWords("hello big world", 9); !slices.Equal(got, []string{"hello big", "world"}) {
		t.Fatal(got)
	}
	if got := wrapWords("abcdefgh", 3); !slices.Equal(got, []string{"abc", "def", "gh"}) {
		t.Fatal(got)
	}
	if got := wrapWords("a\n\nb", 5); !slices.Equal(got, []string{"a", "", "b"}) {
		t.Fatal(got)
	}
}

func TestWrapWordsKeepsIndent(t *testing.T) {
	got := wrapWords("func f() {\n    return  1\n}\na\tb", 40)
	want := []string{"func f() {", "    return  1", "}", "a    b"}
	if !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
	if got := wrapWords("aaa bbb ccc", 7); !slices.Equal(got, []string{"aaa bbb", "ccc"}) {
		t.Fatalf("soft wrap: %q", got)
	}
}
