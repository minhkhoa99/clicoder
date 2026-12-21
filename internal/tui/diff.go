package tui

import (
	"strconv"
	"strings"
)

const (
	diffContext  = 2    // unchanged lines shown around a change
	maxDiffLines = 2000 // larger changed middles show as all removed, then all added
)

// diffText is the compact diff of two texts: rows "<op><line number>\t<text>\n", with 2 lines of
// context; "~\n" marks a gap between hunks. Equal texts give "". CRLF reads as LF.
func diffText(before, after string) string {
	a, b := diffLines(before), diffLines(after)
	p := 0
	for p < len(a) && p < len(b) && a[p] == b[p] {
		p++
	}
	s := 0
	for s < len(a)-p && s < len(b)-p && a[len(a)-1-s] == b[len(b)-1-s] {
		s++
	}
	ops := make([]diffOp, 0, len(a)+len(b))
	for i := range p {
		ops = append(ops, diffOp{' ', i + 1, i + 1, a[i]})
	}
	ops = middleOps(ops, a[p:len(a)-s], b[p:len(b)-s], p)
	for i := len(a) - s; i < len(a); i++ {
		ops = append(ops, diffOp{' ', i + 1, i - len(a) + len(b) + 1, a[i]})
	}
	return hunks(ops)
}

func diffLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// middleOps diffs the part between the common prefix and suffix, which starts after line at.
func middleOps(ops []diffOp, a, b []string, at int) []diffOp {
	if len(a) > maxDiffLines || len(b) > maxDiffLines {
		for i, l := range a {
			ops = append(ops, diffOp{'-', at + i + 1, 0, l})
		}
		for j, l := range b {
			ops = append(ops, diffOp{'+', 0, at + j + 1, l})
		}
		return ops
	}
	lcs, m := lcsTable(a, b), len(b)+1
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			ops = append(ops, diffOp{' ', at + i + 1, at + j + 1, a[i]})
			i, j = i+1, j+1
		case j == len(b) || i < len(a) && lcs[(i+1)*m+j] >= lcs[i*m+j+1]:
			ops = append(ops, diffOp{'-', at + i + 1, 0, a[i]})
			i++
		default:
			ops = append(ops, diffOp{'+', 0, at + j + 1, b[j]})
			j++
		}
	}
	return ops
}

// lcsTable[i*(len(b)+1)+j] is the longest common subsequence of a[i:] and b[j:]; uint16 fits maxDiffLines.
func lcsTable(a, b []string) []uint16 {
	m := len(b) + 1
	t := make([]uint16, (len(a)+1)*m)
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				t[i*m+j] = t[(i+1)*m+j+1] + 1
			} else {
				t[i*m+j] = max(t[(i+1)*m+j], t[i*m+j+1])
			}
		}
	}
	return t
}

// hunks writes the changed rows with their context; "" when nothing changed.
func hunks(ops []diffOp) string {
	keep := make([]bool, len(ops))
	for i, o := range ops {
		if o.op != ' ' {
			for k := max(0, i-diffContext); k <= min(len(ops)-1, i+diffContext); k++ {
				keep[k] = true
			}
		}
	}
	var sb strings.Builder
	for i, o := range ops {
		if !keep[i] {
			continue
		}
		if i > 0 && !keep[i-1] && sb.Len() > 0 {
			sb.WriteString("~\n")
		}
		num := o.new
		if o.op == '-' {
			num = o.old
		}
		sb.WriteString(string(o.op) + strconv.Itoa(num) + "\t" + o.text + "\n")
	}
	return sb.String()
}

// diffRows draws diffText's rows in w columns: the line number right-aligned, the op, the text cut to fit;
// removed rows red, added green, context gray numbers and white text, a gap a gray "⋮".
func diffRows(diff string, w int) []mdLine {
	rows := strings.Split(strings.TrimSuffix(diff, "\n"), "\n")
	numW := 0
	for _, r := range rows {
		num, _, _ := strings.Cut(r, "\t")
		numW = max(numW, len(num)-1)
	}
	out := make([]mdLine, 0, len(rows))
	for _, r := range rows {
		head, text, _ := strings.Cut(r, "\t")
		switch {
		case head == "~":
			out = append(out, mdLine{{Text: "⋮", St: stGray}})
			continue
		case head == "" || !strings.ContainsRune(" -+", rune(head[0])): // "… N more lines"
			out = append(out, mdLine{{Text: clip(r, w), St: stGray}})
			continue
		}
		numSt, textSt := stGray, Style{FG: colWhite}
		switch head[0] {
		case '-':
			numSt, textSt = Style{FG: colRed}, Style{FG: colRed}
		case '+':
			numSt, textSt = Style{FG: colGreen}, Style{FG: colGreen}
		}
		num := strings.Repeat(" ", numW-len(head)+1) + head[1:] + " " + head[:1] + " "
		out = append(out, mdLine{
			{Text: num, St: numSt},
			{Text: clip(strings.ReplaceAll(text, "\t", "    "), w-numW-3), St: textSt},
		})
	}
	return out
}
