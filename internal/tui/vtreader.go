package tui

import (
	"context"
	"io"
	"time"
)

// vtEvents decodes terminal bytes from in into out until EOF or ctx is done. A lone ESC with
// nothing after it for escWait is the Esc key; anything else waits for the rest of its sequence.
func vtEvents(ctx context.Context, in io.Reader, out chan<- Event, escWait time.Duration) {
	chunks := make(chan []byte)
	go readChunks(ctx, in, chunks)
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
			if string(rest) == "\x1b" {
				esc = time.After(escWait)
			}
		case <-esc:
			rest, esc = nil, nil
			if !sendAll(ctx, out, []Event{{Key: KeyEsc}}) {
				return
			}
		}
	}
}

// readChunks copies reads from in to out and closes out at EOF or on a read error.
func readChunks(ctx context.Context, in io.Reader, out chan<- []byte) {
	defer close(out)
	buf := make([]byte, 4096)
	for {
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
