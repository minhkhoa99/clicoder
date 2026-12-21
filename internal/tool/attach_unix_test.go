//go:build unix

package tool

import (
	"context"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Reading a named pipe would block until a writer comes.
func TestAttachFIFO(t *testing.T) {
	root := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(root, "p"), 0o644); err != nil {
		t.Skip(err)
	}
	done := make(chan string, 1)
	go func() { out, _ := Attach(context.Background(), root, "@p"); done <- out }()
	select {
	case got := <-done:
		if got != "@p" {
			t.Fatalf("%q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Attach blocked on a FIFO")
	}
}
