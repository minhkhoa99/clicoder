package tui

import (
	"context"
	"os"
	"os/exec"
	"strings"
)

// editorCmd is $VISUAL, else $EDITOR, else notepad on Windows and vi elsewhere, split into words.
// Windows paths hold spaces: a leading double-quoted word is one, and so are the most leading words
// that together name an existing file (C:\Program Files\Ed\ed.exe -n).
func editorCmd(getenv func(string) string, goos string, exists func(string) bool) []string {
	v := strings.TrimSpace(getenv("VISUAL"))
	if v == "" {
		v = strings.TrimSpace(getenv("EDITOR"))
	}
	switch {
	case v == "" && goos == "windows":
		return []string{"notepad"}
	case v == "":
		return []string{"vi"}
	}
	if q, ok := strings.CutPrefix(v, `"`); ok {
		if exe, rest, ok := strings.Cut(q, `"`); ok {
			return append([]string{exe}, strings.Fields(rest)...)
		}
	}
	words := strings.Fields(v)
	for i := len(words); i > 1; i-- {
		if p := strings.Join(words[:i], " "); exists(p) {
			return append([]string{p}, words[i:]...)
		}
	}
	return words
}

// isFile reports whether p is an existing file.
func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

// editText runs the editor argv on a temp file holding text and returns the file's text after it
// exits, with Unix newlines and trailing newlines trimmed.
func editText(ctx context.Context, argv []string, text string) (string, error) {
	f, err := os.CreateTemp("", "clicoder-*.md")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(f.Name()) }() // a temp file left behind is harmless
	_, werr := f.WriteString(text)
	if err := f.Close(); werr != nil || err != nil {
		return "", cmpErr(werr, err)
	}
	cmd := exec.CommandContext(ctx, argv[0], append(argv[1:], f.Name())...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return "", err
	}
	b, err := os.ReadFile(f.Name())
	if err != nil {
		return "", err
	}
	return strings.TrimRight(newlines(string(b)), "\n"), nil
}

// cmpErr is the first non-nil error.
func cmpErr(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

// editInput leaves the full screen, edits the input in the external editor and comes back with a
// full repaint at the terminal's size now. A failed edit keeps the input and says why.
func (l *loop) editInput(ctx context.Context, s State) State {
	err := l.c.Suspend()
	if err == nil {
		// An interrupt typed in the editor reaches us too (same console or process group): it must
		// neither kill the editor, which handles it itself, nor quit the UI afterwards.
		var text string
		text, err = l.edit(context.WithoutCancel(ctx), s.Input.Text())
		drain(l.sig)
		if err == nil {
			s.Input = setInput(s.Input, text)
		}
	}
	err = cmpErr(err, l.c.Resume()) // also after a failed Suspend, which may have got half way
	l.prev = nil
	if w, h, serr := l.c.Size(); serr == nil {
		s.W, s.H = w, h
	}
	if err != nil {
		s.Notice = "editor: " + err.Error()
	}
	return s
}

// drain drops the signals queued on c.
func drain(c <-chan os.Signal) {
	for {
		select {
		case <-c:
		default:
			return
		}
	}
}
