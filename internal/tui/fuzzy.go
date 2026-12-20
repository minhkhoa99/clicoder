package tui

import (
	"slices"
	"strings"
)

// fuzzyScore matches the runes of query in order in s, case ignored. Each match scores 1, plus 10 when
// it follows the previous match, plus 8 at the start of a word, plus 10 at the start of s.
func fuzzyScore(query, s string) (int, bool) {
	q := []rune(strings.ToLower(query))
	rs := []rune(strings.ToLower(s))
	score, qi, last := 0, 0, -2
	for i := 0; i < len(rs) && qi < len(q); i++ {
		if rs[i] != q[qi] {
			continue
		}
		score++
		if i == last+1 {
			score += 10
		}
		if i == 0 || strings.ContainsRune("-_/. ", rs[i-1]) {
			score += 8
		}
		if i == 0 {
			score += 10
		}
		qi, last = qi+1, i
	}
	return score, qi == len(q)
}

// filterItems keeps the items whose name matches query, best first; ties put the shorter name, then
// the smaller one, first. An empty query keeps the order given.
func filterItems(items []Item, query string) []Item {
	if query == "" {
		return items
	}
	var out []scoredItem
	for _, it := range items {
		if n, ok := fuzzyScore(query, it.Name); ok {
			out = append(out, scoredItem{it, n})
		}
	}
	slices.SortStableFunc(out, func(a, b scoredItem) int {
		if a.n != b.n {
			return b.n - a.n
		}
		if d := len(a.it.Name) - len(b.it.Name); d != 0 {
			return d
		}
		return strings.Compare(a.it.Name, b.it.Name)
	})
	res := make([]Item, len(out))
	for i, x := range out {
		res[i] = x.it
	}
	return res
}
