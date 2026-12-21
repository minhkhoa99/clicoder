//go:build unix

package tool

import (
	"encoding/json"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A named pipe would block the read, and the turn with it.
func TestPreviewSkipsFIFO(t *testing.T) {
	root := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(root, "p"), 0o644); err != nil {
		t.Skip(err)
	}
	in, _ := json.Marshal(map[string]string{"path": "p", "content": "x"})
	done := make(chan bool, 1)
	go func() { _, _, _, ok := Preview(root, "write", in); done <- ok }()
	select {
	case ok := <-done:
		if ok {
			t.Fatal("a FIFO has no preview")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Preview blocked on a FIFO")
	}
}
