package tui

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// openEditor sends Ctrl+P, "editor", Enter.
func openEditor(c *fakeConsole) {
	c.send(Event{Key: KeyRune, Rune: 'p', Mod: ModCtrl})
	c.send(typeEvents("editor")...)
	c.send(key(KeyEnter, 0))
}

func TestRunEditorSuspendFailResumes(t *testing.T) {
	c := newFake()
	c.suspendErr = errors.New("half suspended")
	openEditor(c)
	close(c.evs)
	edited := false
	o := Options{Getenv: noEnv, edit: func(context.Context, string) (string, error) { edited = true; return "", nil }}
	_ = run(context.Background(), c, o, time.Now)
	if edited || !slices.Equal(c.calls, []string{"suspend", "resume"}) {
		t.Fatal("a failed suspend is undone and the editor not run:", c.calls, edited)
	}
	if _, after, _ := strings.Cut(c.output(), "<resumed>"); !strings.Contains(after, "editor: half suspended") {
		t.Fatalf("%q", after)
	}
}

func TestRunEditorResizeAfter(t *testing.T) {
	c := newFake()
	openEditor(c)
	close(c.evs)
	o := Options{Getenv: noEnv, edit: func(context.Context, string) (string, error) {
		c.mu.Lock()
		c.w, c.h = 100, 30
		c.mu.Unlock()
		return "x", nil
	}}
	_ = run(context.Background(), c, o, time.Now)
	if _, after, _ := strings.Cut(c.output(), "<resumed>"); !strings.Contains(after, "\x1b[30;") {
		t.Fatal("repaint at the size the terminal has after the editor")
	}
}

func TestRunInterruptQuits(t *testing.T) {
	c, sig := newFake(), make(chan os.Signal, 1)
	sig <- os.Interrupt
	if err := run(context.Background(), c, Options{Getenv: noEnv, interrupts: sig}, time.Now); err != nil {
		t.Fatal(err)
	}
}

func TestRunInterruptDuringEditorIgnored(t *testing.T) {
	c, sig := newFake(), make(chan os.Signal, 1)
	openEditor(c)
	c.send(typeEvents("!")...)
	close(c.evs)
	o := Options{Getenv: noEnv, interrupts: sig, edit: func(context.Context, string) (string, error) {
		sig <- os.Interrupt // C-g in emacs -nw: the whole process group gets SIGINT
		return "kept", nil
	}}
	err := run(context.Background(), c, o, time.Now)
	_, after, _ := strings.Cut(c.output(), "<resumed>")
	if !errors.Is(err, io.EOF) || !strings.Contains(after, "kept") || !strings.Contains(after, "!") {
		t.Fatalf("the UI goes on after the editor: %v", err)
	}
}

// blockingReader says when a Read starts, then blocks it until release is closed and reports EOF.
type blockingReader struct{ entered, release chan struct{} }

func (r blockingReader) Read([]byte) (int, error) {
	r.entered <- struct{}{}
	<-r.release
	return 0, io.EOF
}

func TestVTEventsWaitsForItsReader(t *testing.T) {
	r := blockingReader{make(chan struct{}, 1), make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { vtEvents(ctx, r, make(chan Event), time.Millisecond); close(done) }()
	<-r.entered
	cancel()
	select {
	case <-done:
		t.Fatal("vtEvents returned while its reader was still in Read")
	case <-time.After(50 * time.Millisecond):
	}
	close(r.release)
	<-done
}
