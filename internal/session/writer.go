package session

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Open creates or appends to <dir>/<id>.jsonl.
func Open(dir, id string) (*Writer, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("session open: %w", err)
	}
	if err := ignoreInGit(dir); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, id+".jsonl")
	if err := dropTornTail(path); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("session open: %w", err)
	}
	buf := bufio.NewWriter(f)
	enc := json.NewEncoder(buf)
	enc.SetEscapeHTML(false)
	return &Writer{f: f, buf: buf, enc: enc}, nil
}

// Append buffers one event; call Flush at step boundaries.
func (w *Writer) Append(e Event) error {
	if err := w.enc.Encode(e); err != nil {
		return fmt.Errorf("session append: %w", err)
	}
	return nil
}

// Flush writes buffered events to disk.
func (w *Writer) Flush() error {
	if err := w.buf.Flush(); err != nil {
		return fmt.Errorf("session flush: %w", err)
	}
	return nil
}

// Close flushes and closes the file.
func (w *Writer) Close() error {
	return errors.Join(w.Flush(), w.f.Close())
}
