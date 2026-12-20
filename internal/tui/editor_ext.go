package tui

import (
	"context"
	"os"
	"os/exec"
	"strings"
)

// editorCmd is $VISUAL, else $EDITOR, else notepad on Windows and vi elsewhere, split into words. A
// leading double-quoted word may hold spaces, as Windows paths do.
func editorCmd(getenv func(string) string, goos string) []string {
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
	return strings.Fields(v)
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
// full repaint. A failed edit keeps the input and says why.
func (l *loop) editInput(ctx context.Context, s State) State {
	if err := l.c.Suspend(); err != nil {
		s.Notice = "editor: " + err.Error()
		return s
	}
	// An interrupt typed in the editor reaches us too (same console or process group): it must not
	// kill the editor, which handles it itself.
	text, err := l.edit(context.WithoutCancel(ctx), s.Input.Text())
	rerr := l.c.Resume()
	l.prev = nil
	switch {
	case err != nil:
		s.Notice = "editor: " + err.Error()
	case rerr != nil:
		s.Notice = "editor: " + rerr.Error()
		s.Input = setInput(s.Input, text)
	default:
		s.Input = setInput(s.Input, text)
	}
	return s
}
