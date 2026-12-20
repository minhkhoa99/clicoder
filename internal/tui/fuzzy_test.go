package tui

import (
	"slices"
	"testing"
)

func score(t *testing.T, q, s string) int {
	t.Helper()
	n, ok := fuzzyScore(q, s)
	if !ok {
		t.Fatalf("%q must match %q", q, s)
	}
	return n
}

func TestFuzzyScore(t *testing.T) {
	for _, c := range [][2]string{{"", "help"}, {"hp", "help"}, {"HE", "help"}} {
		score(t, c[0], c[1])
	}
	if _, ok := fuzzyScore("ph", "help"); ok {
		t.Fatal("out of order must not match")
	}
	if score(t, "he", "help") <= score(t, "he", "the-help") {
		t.Error("string start must win")
	}
	if score(t, "cl", "clear") <= score(t, "cl", "compact-list") {
		t.Error("adjacent must win")
	}
	if score(t, "ed", "my-edit") <= score(t, "ed", "mended") {
		t.Error("word start must win")
	}
}

func names(items []Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Name
	}
	return out
}

func TestFilterItems(t *testing.T) {
	b := builtinCommands()
	if got := names(filterItems(b, "")); !slices.Equal(got, names(b)) {
		t.Fatal("empty query keeps order", got)
	}
	if got := names(filterItems(b, "c")); !slices.Equal(got, []string{"clear", "compact", "connect"}) {
		t.Fatal(got)
	}
	tie := []Item{{Name: "xab"}, {Name: "xaa"}, {Name: "xa"}}
	if got := names(filterItems(tie, "x")); !slices.Equal(got, []string{"xa", "xaa", "xab"}) {
		t.Fatal("ties: shorter, then name", got)
	}
}
