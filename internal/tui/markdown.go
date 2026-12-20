package tui

import (
	"strings"
)

var (
	stText  = Style{FG: colWhite}
	stGray  = Style{FG: colGray}
	stCode  = Style{FG: colWhite, BG: colCodeBlock}
	stLabel = Style{FG: colGray, BG: colCodeBlock}
)

// renderMarkdown renders the AI's Markdown into rows at most w columns wide. With partial, the text after the
// last "\n" is still streaming: it is shown raw, since its marks may not be closed yet.
func renderMarkdown(src string, w int, partial bool) []mdLine {
	w = max(w, 1)
	lines := strings.Split(strings.ReplaceAll(src, "\t", "    "), "\n")
	tail := ""
	if partial {
		tail, lines = lines[len(lines)-1], lines[:len(lines)-1]
	}
	var out []mdLine
	for i := 0; i < len(lines); {
		rows, next := mdBlock(lines, i, w)
		out, i = append(out, rows...), next
	}
	if tail != "" {
		for _, part := range breakWidth(tail, w) {
			out = append(out, mdLine{{Text: part, St: stText}})
		}
	}
	return out
}

// mdKind classifies the line at i: blank, fence, rule, heading, quote, list item, table, or paragraph text.
func mdKind(lines []string, i int) byte {
	t := strings.TrimSpace(lines[i])
	switch {
	case t == "":
		return 'b'
	case strings.HasPrefix(t, "```"):
		return 'f'
	case isRule(t):
		return 'r'
	case headingLevel(t) > 0:
		return 'h'
	case strings.HasPrefix(t, ">"):
		return 'q'
	case listMarker(t) != "":
		return 'l'
	case strings.HasPrefix(t, "|") && i+1 < len(lines) && isTableSep(lines[i+1]):
		return 't'
	}
	return 'p'
}

// mdBlock renders the block that starts at line i and returns the index after it.
func mdBlock(lines []string, i, w int) ([]mdLine, int) {
	t := strings.TrimSpace(lines[i])
	switch mdKind(lines, i) {
	case 'b':
		for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
			i++
		}
		return []mdLine{nil}, i
	case 'f':
		return mdFence(lines, i, w)
	case 'r':
		return []mdLine{{{Text: strings.Repeat("─", w), St: stGray}}}, i + 1
	case 'h':
		bold := Style{FG: colWhite, Bold: true}
		return wrapSpans(inline(strings.TrimSpace(t[headingLevel(t):]), bold), w, nil, nil), i + 1
	case 'q':
		bar := []span{{Text: "│ ", St: stGray}}
		text := strings.TrimSpace(strings.TrimPrefix(t, ">"))
		return wrapSpans(inline(text, Style{FG: colWhite, Italic: true}), w, bar, bar), i + 1
	case 'l':
		return mdList(lines[i], w), i + 1
	case 't':
		return mdTable(lines, i, w)
	}
	j := i + 1
	for j < len(lines) && mdKind(lines, j) == 'p' {
		j++
	}
	parts := make([]string, 0, j-i)
	for _, l := range lines[i:j] {
		parts = append(parts, strings.TrimSpace(l))
	}
	return wrapSpans(inline(strings.Join(parts, " "), stText), w, nil, nil), j
}

// mdFence renders a fenced code block: a label row, then code rows on the code background, cut, never
// wrapped. An unclosed fence runs to the end.
func mdFence(lines []string, i, w int) ([]mdLine, int) {
	lang := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), "```"))
	j := i + 1
	for j < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[j]), "```") {
		j++
	}
	out := []mdLine{codeRow([]span{{Text: lang, St: stLabel}}, w)}
	for _, l := range highlightLines(lang, lines[i+1:j]) {
		out = append(out, codeRow(l, w))
	}
	return out, min(j+1, len(lines))
}

// codeRow puts a code line on the code background, cut to w and padded to w.
func codeRow(sp []span, w int) mdLine {
	row := make(mdLine, 0, len(sp)+1)
	for _, s := range cutSpans(sp, w) {
		s.St.BG = colCodeBlock
		row = append(row, s)
	}
	if pad := w - spansWidth(row); pad > 0 {
		row = append(row, span{Text: strings.Repeat(" ", pad), St: stCode})
	}
	return row
}

// highlightLines styles code lines; one plain span per line until the highlighter lands.
func highlightLines(_ string, lines []string) [][]span {
	out := make([][]span, len(lines))
	for i, l := range lines {
		out[i] = []span{{Text: l, St: stCode}}
	}
	return out
}

// mdList renders a list item: "•" for -, * and +, numbers kept, 2 columns per nesting level, wrapped
// lines hanging under the text.
func mdList(l string, w int) []mdLine {
	t := strings.TrimSpace(l)
	mark := listMarker(t)
	indent := strings.Repeat(" ", (len(l)-len(strings.TrimLeft(l, " ")))/2*2)
	shown := mark
	if mark == "- " || mark == "* " || mark == "+ " {
		shown = "• "
	}
	first := []span{{Text: indent + shown, St: stText}}
	rest := []span{{Text: strings.Repeat(" ", len(indent)+strWidth(shown)), St: stText}}
	return wrapSpans(inline(strings.TrimSpace(t[len(mark):]), stText), w, first, rest)
}

// listMarker is the item marker t starts with ("- ", "1. "), or "".
func listMarker(t string) string {
	for _, m := range []string{"- ", "* ", "+ "} {
		if strings.HasPrefix(t, m) {
			return m
		}
	}
	n := len(t) - len(strings.TrimLeft(t, "0123456789"))
	if n > 0 && n < 10 && strings.HasPrefix(t[n:], ". ") {
		return t[:n+2]
	}
	return ""
}

// headingLevel is the number of leading "#" of a heading, or 0.
func headingLevel(t string) int {
	n := len(t) - len(strings.TrimLeft(t, "#"))
	if n < 1 || n > 6 || !strings.HasPrefix(t[n:], " ") {
		return 0
	}
	return n
}

// isRule reports a thematic break: three or more of one of - * _.
func isRule(t string) bool {
	t = strings.ReplaceAll(t, " ", "")
	return len(t) >= 3 && strings.Trim(t, t[:1]) == "" && strings.Contains("-*_", t[:1])
}
