package tui

import (
	"context"
	"io"
	"testing"
	"time"
)

func TestVTReaderLoneEsc(t *testing.T) {
	r, w := io.Pipe()
	out := make(chan Event, 8)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go vtEvents(ctx, r, out, 50*time.Millisecond)
	_, _ = w.Write([]byte("\x1b"))
	if ev := <-out; ev.Key != KeyEsc {
		t.Fatal(ev)
	}
	_, _ = w.Write([]byte("\x1b["))
	time.Sleep(10 * time.Millisecond)
	_, _ = w.Write([]byte("A"))
	if ev := <-out; ev.Key != KeyUp {
		t.Fatal("split arrow", ev)
	}
}

func TestVTReaderEOF(t *testing.T) {
	r, w := io.Pipe()
	done := make(chan struct{})
	go func() {
		vtEvents(context.Background(), r, make(chan Event, 1), time.Millisecond)
		close(done)
	}()
	_ = w.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("vtEvents did not return at EOF")
	}
}

func TestVTReaderPartialCSITimesOut(t *testing.T) {
	r, w := io.Pipe()
	out := make(chan Event, 8)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go vtEvents(ctx, r, out, 20*time.Millisecond)
	_, _ = w.Write([]byte("\x1b["))
	if ev := <-out; ev != (Event{Key: KeyRune, Rune: '[', Mod: ModAlt}) {
		t.Fatal(ev)
	}
	_, _ = w.Write([]byte("a"))
	if ev := <-out; ev.Rune != 'a' {
		t.Fatal("key after a lone Alt+[ swallowed", ev)
	}
}
