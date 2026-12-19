package ui

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"
)

// Ctrl+C at a y/N prompt must return at once, and the line the user types next must
// reach the next reader instead of being swallowed by the abandoned prompt.
func TestApproveCancelKeepsNextLine(t *testing.T) {
	r, w := io.Pipe()
	p := &Prompter{In: bufio.NewReader(r), Out: &bytes.Buffer{}}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(30 * time.Millisecond); cancel() }()
	done := make(chan error, 1)
	go func() {
		_, err := p.Approve(ctx, "shell", json.RawMessage(`{"command":"make"}`))
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Approve ignored ctx")
	}
	go func() { _, _ = w.Write([]byte("next request\n")) }()
	s, err := p.ReadLine(context.Background())
	if err != nil || s != "next request" {
		t.Fatalf("s=%q err=%v", s, err)
	}
}
