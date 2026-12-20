package tui

import "unicode"

// wide are the East Asian Wide and Fullwidth ranges, plus emoji, that take two columns.
var wide = [][2]rune{
	{0x1100, 0x115F},
	{0x2E80, 0x303E},
	{0x3041, 0x33FF},
	{0x3400, 0x4DBF},
	{0x4E00, 0x9FFF},
	{0xA000, 0xA4CF},
	{0xAC00, 0xD7A3},
	{0xF900, 0xFAFF},
	{0xFE30, 0xFE4F},
	{0xFF00, 0xFF60},
	{0xFFE0, 0xFFE6},
	{0x1F300, 0x1FAFF},
	{0x20000, 0x3FFFD},
}

// runeWidth is the number of terminal columns r takes: 0 for marks that join the rune before.
func runeWidth(r rune) int {
	switch {
	case r >= 0x200B && r <= 0x200F, r >= 0xFE00 && r <= 0xFE0F, unicode.In(r, unicode.Mn, unicode.Me):
		return 0
	}
	for _, w := range wide {
		if r >= w[0] && r <= w[1] {
			return 2
		}
	}
	return 1
}

// strWidth is the column width of s.
func strWidth(s string) int {
	n := 0
	for _, r := range s {
		n += runeWidth(r)
	}
	return n
}

// clusterEnd is the index after the cluster that starts at i: one rune plus the zero-width runes after it.
func clusterEnd(rs []rune, i int) int {
	if i >= len(rs) {
		return len(rs)
	}
	j := i + 1
	for j < len(rs) && runeWidth(rs[j]) == 0 {
		j++
	}
	return j
}

// prevCluster is the start of the cluster that ends at i.
func prevCluster(rs []rune, i int) int {
	j := i - 1
	for j > 0 && runeWidth(rs[j]) == 0 {
		j--
	}
	return max(j, 0)
}

// clusterWidth is the width of the cluster rs[i:e]; a lone mark counts as one column.
func clusterWidth(rs []rune, i int) int {
	return max(runeWidth(rs[i]), 1)
}
