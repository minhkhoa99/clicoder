package tui

import (
	"slices"
	"strings"
	"unicode"
)

// Apply handles one key. Keys the editor does not use leave it unchanged.
func (e Editor) Apply(ev Event) (Editor, Action) {
	switch {
	case ev.Key == KeyRune && ev.Mod&ModCtrl != 0:
		return e.ctrl(ev.Rune), ActNone
	case ev.Key == KeyRune && ev.Mod&^ModShift == 0:
		return e.splice(e.Cur, e.Cur, []rune{ev.Rune}), ActNone
	case ev.Key == KeyPaste:
		return e.splice(e.Cur, e.Cur, []rune(newlines(ev.Text))), ActNone
	case ev.Key == KeyEnter:
		return e.enter(ev.Mod)
	case ev.Key == KeyUp || ev.Key == KeyDown:
		return e.vertical(ev.Key == KeyUp), ActNone
	}
	return e.edit(ev), ActNone
}

// Text is the input as a string.
func (e Editor) Text() string { return string(e.Buf) }

// Sent clears the input after it was sent and adds it to the history (not twice in a row).
func (e Editor) Sent() Editor {
	t := e.Text()
	if len(e.Hist) == 0 || e.Hist[len(e.Hist)-1] != t {
		e.Hist = append(slices.Clip(e.Hist), t)
	}
	return Editor{Hist: e.Hist, HistPos: len(e.Hist)}
}

// splice replaces Buf[i:j] with ins in a new slice and puts the cursor after ins.
func (e Editor) splice(i, j int, ins []rune) Editor {
	e.Buf = slices.Concat(e.Buf[:i], ins, e.Buf[j:])
	e.Cur = i + len(ins)
	return e
}

// ctrl handles Ctrl+letter: J newline, W word back, U to line start, K to line end.
func (e Editor) ctrl(r rune) Editor {
	switch r {
	case 'j':
		return e.splice(e.Cur, e.Cur, []rune{'\n'})
	case 'w':
		return e.splice(e.wordLeft(), e.Cur, nil)
	case 'u':
		return e.splice(e.lineStart(e.Cur), e.Cur, nil)
	case 'k':
		return e.splice(e.Cur, e.lineEnd(e.Cur), nil)
	}
	return e
}

// enter submits non-blank input; Shift+Enter, or a "\" before the cursor, adds a newline instead.
func (e Editor) enter(mod Mod) (Editor, Action) {
	switch {
	case mod&ModShift != 0:
		return e.splice(e.Cur, e.Cur, []rune{'\n'}), ActNone
	case e.Cur > 0 && e.Buf[e.Cur-1] == '\\':
		return e.splice(e.Cur-1, e.Cur, []rune{'\n'}), ActNone
	case strings.TrimSpace(e.Text()) == "":
		return e, ActNone
	}
	return e, ActSubmit
}

// edit handles cursor movement and deletion keys.
func (e Editor) edit(ev Event) Editor {
	word := ev.Mod&(ModCtrl|ModAlt) != 0
	switch ev.Key {
	case KeyRune:
		return e.altWord(ev)
	case KeyLeft:
		e.Cur = pick(word, e.wordLeft(), prevCluster(e.Buf, e.Cur))
	case KeyRight:
		e.Cur = pick(word, e.wordRight(), clusterEnd(e.Buf, e.Cur))
	case KeyHome:
		e.Cur = e.lineStart(e.Cur)
	case KeyEnd:
		e.Cur = e.lineEnd(e.Cur)
	case KeyBackspace:
		return e.splice(pick(word, e.wordLeft(), prevCluster(e.Buf, e.Cur)), e.Cur, nil)
	case KeyDelete:
		e.Buf = slices.Concat(e.Buf[:e.Cur], e.Buf[clusterEnd(e.Buf, e.Cur):])
	}
	return e
}

// altWord handles the readline word moves Alt+b and Alt+f.
func (e Editor) altWord(ev Event) Editor {
	switch {
	case ev.Mod != ModAlt:
	case ev.Rune == 'b':
		e.Cur = e.wordLeft()
	case ev.Rune == 'f':
		e.Cur = e.wordRight()
	}
	return e
}

// pick is a if cond, else b.
func pick(cond bool, a, b int) int {
	if cond {
		return a
	}
	return b
}

// wordLeft is where the word before the cursor starts: spaces first, then the word.
func (e Editor) wordLeft() int {
	i := e.Cur
	for i > 0 && unicode.IsSpace(e.Buf[i-1]) {
		i--
	}
	for i > 0 && !unicode.IsSpace(e.Buf[i-1]) {
		i--
	}
	return i
}

// wordRight is where the word after the cursor ends.
func (e Editor) wordRight() int {
	i := e.Cur
	for i < len(e.Buf) && unicode.IsSpace(e.Buf[i]) {
		i++
	}
	for i < len(e.Buf) && !unicode.IsSpace(e.Buf[i]) {
		i++
	}
	return i
}

// lineStart is the start of the "\n"-separated line holding i.
func (e Editor) lineStart(i int) int {
	for i > 0 && e.Buf[i-1] != '\n' {
		i--
	}
	return i
}

// lineEnd is the end of the "\n"-separated line holding i.
func (e Editor) lineEnd(i int) int {
	for i < len(e.Buf) && e.Buf[i] != '\n' {
		i++
	}
	return i
}

// newlines turns CRLF and lone CR into "\n".
func newlines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}
