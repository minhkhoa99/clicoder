package tui

import (
	"slices"
	"strings"
	"unicode"
)

var (
	stKeyword = Style{FG: colPurple}
	stType    = Style{FG: colBlue}
	stString  = Style{FG: colGreen}
	stComment = Style{FG: colGray, Italic: true}
	stNumber  = Style{FG: colOrange}
)

// highlightLines colors code lines for lang; an unknown language is plain text. A block comment carries
// from line to line.
func highlightLines(lang string, lines []string) [][]span {
	spec := langs[strings.ToLower(lang)]
	out := make([][]span, len(lines))
	inBlock := false
	for i, l := range lines {
		switch spec {
		case nil:
			out[i] = []span{{Text: l, St: stText}}
		case langDiff:
			out[i] = []span{{Text: l, St: diffStyle(l)}}
		default:
			out[i], inBlock = highlightLine([]rune(l), spec, inBlock)
		}
	}
	return out
}

func diffStyle(l string) Style {
	switch {
	case strings.HasPrefix(l, "@@"):
		return Style{FG: colBlue}
	case strings.HasPrefix(l, "+"):
		return Style{FG: colGreen}
	case strings.HasPrefix(l, "-"):
		return Style{FG: colRed}
	}
	return stText
}

// highlightLine colors one line and reports whether it ends inside a block comment.
func highlightLine(rs []rune, spec *langSpec, inBlock bool) ([]span, bool) {
	var out []span
	i := 0
	for i < len(rs) {
		from := i
		if !inBlock && hasAt(rs, i, spec.Block[0]) {
			inBlock, from = true, i+len([]rune(spec.Block[0]))
		}
		if inBlock {
			j := indexRunes(rs, from, spec.Block[1])
			if j < 0 {
				return append(out, span{Text: string(rs[i:]), St: stComment}), true
			}
			j += len([]rune(spec.Block[1]))
			out, i, inBlock = append(out, span{Text: string(rs[i:j]), St: stComment}), j, false
			continue
		}
		j, st := token(rs, i, spec)
		out, i = append(out, span{Text: string(rs[i:j]), St: st}), j
	}
	return []span(mergeSpans(out)), false
}

// token is the end and style of the token that starts at i, outside block comments.
func token(rs []rune, i int, spec *langSpec) (int, Style) {
	r := rs[i]
	switch {
	case slices.ContainsFunc(spec.Line, func(p string) bool { return hasAt(rs, i, p) }):
		return len(rs), stComment
	case strings.ContainsRune(spec.Quotes, r) && (r != '\'' || i == 0 || !isWordRune(rs[i-1])): // "don't" is text
		return stringEnd(rs, i), stString
	case unicode.IsDigit(r) && (i == 0 || !isIdent(rs[i-1])):
		return identEnd(rs, i+1), stNumber
	case isIdent(r) || strings.ContainsRune("#$-@!", r) && i+1 < len(rs) && unicode.IsLetter(rs[i+1]):
		j := identEnd(rs, i+1)
		return j, identStyle(rs, i, j, spec)
	}
	return i + 1, stText
}

func identStyle(rs []rune, i, j int, spec *langSpec) Style {
	w := string(rs[i:j])
	if spec.Fold {
		w = strings.ToLower(w)
	}
	switch {
	case slices.Contains(spec.Keywords, w), spec == langHTML && isTagName(rs, i):
		return stKeyword
	case slices.Contains(spec.Types, w):
		return stType
	}
	return stText
}

// isTagName: the identifier at i follows "<" or "</".
func isTagName(rs []rune, i int) bool {
	return i > 0 && rs[i-1] == '<' || i > 1 && rs[i-1] == '/' && rs[i-2] == '<'
}

// stringEnd is the index after the string opened at i: its closing quote, skipping \-escapes, or the
// line's end.
func stringEnd(rs []rune, i int) int {
	for j := i + 1; j < len(rs); j++ {
		switch rs[j] {
		case '\\':
			j++
		case rs[i]:
			return j + 1
		}
	}
	return len(rs)
}

func identEnd(rs []rune, j int) int {
	for j < len(rs) && (isIdent(rs[j]) || rs[j] == '.' && j+1 < len(rs) && unicode.IsDigit(rs[j+1])) {
		j++
	}
	return j
}

func isIdent(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// hasAt reports whether p starts at rs[i]; an empty p never does.
func hasAt(rs []rune, i int, p string) bool {
	if p == "" {
		return false
	}
	for _, r := range p {
		if i >= len(rs) || rs[i] != r {
			return false
		}
		i++
	}
	return true
}
