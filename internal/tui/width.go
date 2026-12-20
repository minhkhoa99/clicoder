package tui

import (
	"slices"
	"unicode"
)

// wide are the East Asian Wide and Fullwidth ranges (emoji included), sorted, that take two columns.
var wide = [][2]rune{
	{0x1100, 0x115F},
	{0x231A, 0x231B},
	{0x2329, 0x232A},
	{0x23E9, 0x23EC},
	{0x23F0, 0x23F0},
	{0x23F3, 0x23F3},
	{0x25FD, 0x25FE},
	{0x2614, 0x2615},
	{0x2648, 0x2653},
	{0x267F, 0x267F},
	{0x2693, 0x2693},
	{0x26A1, 0x26A1},
	{0x26AA, 0x26AB},
	{0x26BD, 0x26BE},
	{0x26C4, 0x26C5},
	{0x26CE, 0x26CE},
	{0x26D4, 0x26D4},
	{0x26EA, 0x26EA},
	{0x26F2, 0x26F3},
	{0x26F5, 0x26F5},
	{0x26FA, 0x26FA},
	{0x26FD, 0x26FD},
	{0x2705, 0x2705},
	{0x270A, 0x270B},
	{0x2728, 0x2728},
	{0x274C, 0x274C},
	{0x274E, 0x274E},
	{0x2753, 0x2755},
	{0x2757, 0x2757},
	{0x2795, 0x2797},
	{0x27B0, 0x27B0},
	{0x27BF, 0x27BF},
	{0x2B1B, 0x2B1C},
	{0x2B50, 0x2B50},
	{0x2B55, 0x2B55},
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
	{0x1F004, 0x1F004},
	{0x1F0CF, 0x1F0CF},
	{0x1F18E, 0x1F18E},
	{0x1F191, 0x1F19A},
	{0x1F200, 0x1F265},
	{0x1F300, 0x1FAFF},
	{0x20000, 0x3FFFD},
}

// runeWidth is the number of terminal columns r takes: 0 for marks that join the rune before.
func runeWidth(r rune) int {
	switch {
	case r < 0x300:
		return 1
	case r >= 0x200B && r <= 0x200F, r >= 0xFE00 && r <= 0xFE0F, unicode.In(r, unicode.Mn, unicode.Me):
		return 0
	}
	i, _ := slices.BinarySearchFunc(wide, r, func(w [2]rune, r rune) int { return int(w[1] - r) })
	if i < len(wide) && r >= wide[i][0] {
		return 2
	}
	return 1
}

// strWidth is the column width of s, measured cluster by cluster like the frame draws it.
func strWidth(s string) int {
	rs := []rune(s)
	n := 0
	for i := 0; i < len(rs); i = clusterEnd(rs, i) {
		n += clusterWidth(rs, i)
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

// clusterWidth is the width of the cluster at i; a lone mark counts as one column (it is drawn on a space).
func clusterWidth(rs []rune, i int) int {
	return max(runeWidth(rs[i]), 1)
}
