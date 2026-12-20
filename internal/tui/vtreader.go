package tui

import (
	"bytes"
	"context"
	"io"
	"time"
)

// vtEvents decodes terminal bytes from in into out until EOF or ctx is done. Input that starts with
// ESC and stays incomplete for escWait is flushed as keys (Esc, Alt+x); an open paste waits for its end.
func vtEvents(ctx context.Context, in io.Reader, out chan<- Event, escWait time.Duration) {
	chunks := make(chan []byte)
	go readChunks(ctx, in, chunks)
	defer drainChunks(chunks) // return only once the reader is out of Read, so nothing reads after us
	var rest []byte
	var esc <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case b, ok := <-chunks:
			if !ok {
				return
			}
			var evs []Event
			evs, rest = decodeVT(append(rest, b...))
			if !sendAll(ctx, out, evs) {
				return
			}
			esc = nil
			if escPending(rest) {
				esc = time.After(escWait)
			}
		case <-esc:
			evs := flushEsc(rest)
			rest, esc = nil, nil
			if !sendAll(ctx, out, evs) {
				return
			}
		}
	}
}

// escPending reports whether rest is an ESC-led sequence that may never complete; an open paste
// is waited for whatever its length.
func escPending(rest []byte) bool {
	return len(rest) > 0 && rest[0] == 0x1b && !bytes.HasPrefix(rest, []byte(pasteStart))
}

// readChunks copies reads from in to out and closes out at EOF or on a read error.
func readChunks(ctx context.Context, in io.Reader, out chan<- []byte) {
	defer close(out)
	buf := make([]byte, 4096)
	for ctx.Err() == nil {
		n, err := in.Read(buf)
		if n > 0 {
			select {
			case out <- append([]byte(nil), buf[:n]...):
			case <-ctx.Done():
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// drainChunks waits for readChunks to close chunks, dropping what it still sends.
func drainChunks(chunks <-chan []byte) {
	for range chunks {
	}
}

// sendAll sends evs to out; false when ctx ended first.
func sendAll(ctx context.Context, out chan<- Event, evs []Event) bool {
	for _, ev := range evs {
		select {
		case out <- ev:
		case <-ctx.Done():
			return false
		}
	}
	return true
}
