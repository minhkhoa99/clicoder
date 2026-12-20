package evolve

import "strings"

// foldContext is how many unchanged lines stay visible next to a change.
const foldContext = 2

// Diff renders a line diff of old to new: "  " same, "- " removed, "+ " added. Unchanged
// runs longer than two context lines on each side fold to "  …". Pure.
func Diff(old, new string) string {
	a, b := lines(old), lines(new)
	ops := lcsOps(a, b)
	var sb strings.Builder
	for i := 0; i < len(ops); {
		j := i
		for j < len(ops) && ops[j][0] == ' ' {
			j++
		}
		writeSame(&sb, ops[i:j], i == 0, j == len(ops))
		for ; j < len(ops) && ops[j][0] != ' '; j++ {
			sb.WriteString(ops[j] + "\n")
		}
		i = j
	}
	return sb.String()
}

// writeSame writes a run of unchanged lines, folding all but the context next to changes.
func writeSame(sb *strings.Builder, run []string, atStart, atEnd bool) {
	head, tail := foldContext, foldContext
	if atStart {
		head = 0
	}
	if atEnd {
		tail = 0
	}
	if len(run) <= head+tail || len(run) <= 2*foldContext {
		for _, l := range run {
			sb.WriteString(l + "\n")
		}
		return
	}
	for _, l := range run[:head] {
		sb.WriteString(l + "\n")
	}
	sb.WriteString("  …\n")
	for _, l := range run[len(run)-tail:] {
		sb.WriteString(l + "\n")
	}
}

// lcsOps walks a longest-common-subsequence table into prefixed lines.
func lcsOps(a, b []string) []string {
	n, m := len(a), len(b)
	t := make([][]int, n+1)
	for i := range t {
		t[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			t[i][j] = max(t[i+1][j], t[i][j+1])
			if a[i] == b[j] {
				t[i][j] = t[i+1][j+1] + 1
			}
		}
	}
	ops := make([]string, 0, n+m)
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && a[i] == b[j]:
			ops, i, j = append(ops, "  "+a[i]), i+1, j+1
		case i < n && (j == m || t[i+1][j] >= t[i][j+1]): // removals before additions
			ops, i = append(ops, "- "+a[i]), i+1
		default:
			ops, j = append(ops, "+ "+b[j]), j+1
		}
	}
	return ops
}

func lines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, "\r\n", "\n") // a CRLF file differs from the LF candidate only in endings
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}
