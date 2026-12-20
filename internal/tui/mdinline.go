package tui

import (
	"slices"
	"unicode"
)

// inline styles s's inline marks on top of st: **bold**, *italic* or _italic_, `code` and [text](url).
// A mark without its closing partner is text.
func inline(s string, st Style) []span {
	rs := []rune(s)
	var out []span
	start := 0
	for i := 0; i < len(rs); {
		sub, next := inlineMark(rs, i, st)
		if next == 0 {
			i++
			continue
		}
		if i > start {
			out = append(out, span{Text: string(rs[start:i]), St: st})
		}
		out, i, start = append(out, sub...), next, next
	}
	if start < len(rs) {
		out = append(out, span{Text: string(rs[start:]), St: st})
	}
	return out
}

// inlineMark renders the mark that opens at i and returns the index after it, or 0 when none does.
func inlineMark(rs []rune, i int, st Style) ([]span, int) {
	switch {
	case rs[i] == '`':
		if j := indexRunes(rs, i+1, "`"); j > i+1 {
			return []span{{Text: string(rs[i+1 : j]), St: Style{FG: colWhite, BG: colInlineCode}}}, j + 1
		}
	case (rs[i] == '*' || rs[i] == '_') && i+1 < len(rs) && rs[i+1] == rs[i] && opensEmphasis(rs, i):
		if j := closeStrong(rs, i); j > 0 {
			bold := st
			bold.Bold = true
			return inline(string(rs[i+2:j]), bold), j + 2
		}
	case (rs[i] == '*' || rs[i] == '_') && opensEmphasis(rs, i):
		if j := closeEmphasis(rs, i); j > 0 {
			it := st
			it.Italic = true
			return inline(string(rs[i+1:j]), it), j + 1
		}
	case rs[i] == '[':
		return link(rs, i, st)
	}
	return nil, 0
}

// link renders [text](url) at i: the text underlined, then the url in gray. The text's brackets must
// balance, so "list[0] … [a](u)" links only "a".
func link(rs []rune, i int, st Style) ([]span, int) {
	j := closeBracket(rs, i)
	if j < 0 || j+1 >= len(rs) || rs[j+1] != '(' {
		return nil, 0
	}
	k := indexRunes(rs, j+2, ")")
	if k < 0 {
		return nil, 0
	}
	ul := st
	ul.Underline = true
	return append(inline(string(rs[i+1:j]), ul), span{Text: " " + string(rs[j+2:k]), St: stGray}), k + 1
}

// opensEmphasis: a * or _ not inside a word and followed by text.
func opensEmphasis(rs []rune, i int) bool {
	return (i == 0 || !isWordRune(rs[i-1])) && i+1 < len(rs) && !unicode.IsSpace(rs[i+1])
}

// closeEmphasis is the index of the mark that closes the emphasis opened at i, or 0. A doubled mark is
// strong emphasis inside it, not its end.
func closeEmphasis(rs []rune, i int) int {
	for j := i + 2; j < len(rs); j++ {
		switch {
		case rs[j] != rs[i]:
		case j+1 < len(rs) && rs[j+1] == rs[i]:
			j++
		case !unicode.IsSpace(rs[j-1]) && (j+1 == len(rs) || !isWordRune(rs[j+1])):
			return j
		}
	}
	return 0
}

// closeStrong is the index of the "**" or "__" that closes the one opened at i, or 0.
func closeStrong(rs []rune, i int) int {
	for j := i + 3; j+1 < len(rs); j++ {
		if rs[j] == rs[i] && rs[j+1] == rs[i] && !unicode.IsSpace(rs[j-1]) && (j+2 == len(rs) || !isWordRune(rs[j+2])) {
			return j
		}
	}
	return 0
}

// closeBracket is the index of the "]" that closes the "[" at i, or -1.
func closeBracket(rs []rune, i int) int {
	depth := 0
	for j := i; j < len(rs); j++ {
		switch rs[j] {
		case '[':
			depth++
		case ']':
			if depth--; depth == 0 {
				return j
			}
		}
	}
	return -1
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// indexRunes is the index of sub in rs at or after from, or -1.
func indexRunes(rs []rune, from int, sub string) int {
	for j := max(from, 0); j < len(rs); j++ {
		if hasAt(rs, j, sub) {
			return j
		}
	}
	return -1
}

// wrapSpans wraps styled text at spaces into rows at most w wide. first starts the first row, rest the
// others (a list's hanging indent, a quote's bar). A word wider than a row is broken between clusters.
func wrapSpans(sp []span, w int, first, rest []span) []mdLine {
	room := max(w-spansWidth(rest), 1)
	line, col := slices.Clone(first), spansWidth(first)
	start := col
	var out []mdLine
	for _, word := range splitWords(sp) {
		for _, chunk := range chunkWord(word, room) {
			sep, ww := chunk[0], spansWidth(chunk[1:])
			if col > start && col+strWidth(sep.Text)+ww > w {
				out = append(out, mergeSpans(line))
				line, col = slices.Clone(rest), spansWidth(rest)
				start = col
			}
			if col > start {
				line, col = append(line, sep), col+strWidth(sep.Text)
			}
			line, col = append(line, chunk[1:]...), col+ww
		}
	}
	return append(out, mergeSpans(line))
}

// splitWords splits styled text at whitespace. Each word starts with its separator: one space in the
// style of the whitespace before it.
func splitWords(sp []span) [][]span {
	var words [][]span
	var cur []span
	sep := stText
	for _, s := range sp {
		for _, r := range s.Text {
			switch {
			case unicode.IsSpace(r):
				words, cur, sep = appendWord(words, cur), nil, s.St
			case cur == nil:
				cur = []span{{Text: " ", St: sep}, {Text: string(r), St: s.St}}
			case cur[len(cur)-1].St == s.St:
				cur[len(cur)-1].Text += string(r) // never the separator: a word has a rune after it
			default:
				cur = append(cur, span{Text: string(r), St: s.St})
			}
		}
	}
	return appendWord(words, cur)
}

func appendWord(words [][]span, w []span) [][]span {
	if w == nil {
		return words
	}
	return append(words, w)
}

// chunkWord breaks a word wider than room into chunks; the chunks after the first have no separator.
func chunkWord(word []span, room int) [][]span {
	if spansWidth(word[1:]) <= room {
		return [][]span{word}
	}
	var out [][]span
	cur, col := []span{word[0]}, 0
	for _, p := range word[1:] {
		rs := []rune(p.Text)
		for i := 0; i < len(rs); i = clusterEnd(rs, i) {
			if cw := clusterWidth(rs, i); col+cw > room && col > 0 {
				out, cur, col = append(out, cur), []span{{St: p.St}}, 0
			}
			cur, col = append(cur, span{Text: string(rs[i:clusterEnd(rs, i)]), St: p.St}), col+clusterWidth(rs, i)
		}
	}
	return append(out, cur)
}

// mergeSpans joins neighbors of one style and drops empty spans.
func mergeSpans(sp []span) mdLine {
	out := make(mdLine, 0, len(sp))
	for _, s := range sp {
		switch {
		case s.Text == "":
		case len(out) > 0 && out[len(out)-1].St == s.St:
			out[len(out)-1].Text += s.Text
		default:
			out = append(out, s)
		}
	}
	return out
}

// cutSpans cuts styled text to w columns, ending in "…" when it was cut.
func cutSpans(sp []span, w int) []span {
	if spansWidth(sp) <= w {
		return sp
	}
	out, col := make([]span, 0, len(sp)), 0
	for _, s := range sp {
		if sw := strWidth(s.Text); col+sw > w-1 {
			return append(out, span{Text: clip(s.Text, max(w-1-col, 0)) + "…", St: s.St})
		}
		out, col = append(out, s), col+strWidth(s.Text)
	}
	return out
}

func spansWidth(sp []span) int {
	n := 0
	for _, s := range sp {
		n += strWidth(s.Text)
	}
	return n
}
