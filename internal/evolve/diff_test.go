package evolve

import (
	"fmt"
	"strings"
	"testing"
)

func TestDiff(t *testing.T) {
	if got := Diff("a\nb\nc", "a\nB\nc"); got != "  a\n- b\n+ B\n  c\n" {
		t.Fatalf("diff %q", got)
	}
	if got := Diff("", "x\n"); got != "+ x\n" {
		t.Fatalf("new file diff %q", got)
	}
}

func TestDiffFolds(t *testing.T) {
	var old, nw []string
	for i := 1; i <= 20; i++ {
		old = append(old, fmt.Sprintf("l%d", i))
		nw = append(nw, fmt.Sprintf("l%d", i))
	}
	nw[9] = "X"
	got := Diff(strings.Join(old, "\n"), strings.Join(nw, "\n"))
	want := "  …\n  l8\n  l9\n- l10\n+ X\n  l11\n  l12\n  …\n"
	if got != want {
		t.Fatalf("folded diff\n%s\nwant\n%s", got, want)
	}
}
