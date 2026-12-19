package tool

import "strconv"

// Write keeps the first max bytes in head and the most recent max bytes in tail.
func (b *capBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if room := b.max - len(b.head); room > 0 {
		k := min(room, len(p))
		b.head, p = append(b.head, p[:k]...), p[k:]
	}
	b.tail = append(b.tail, p...)
	if extra := len(b.tail) - b.max; extra > b.max {
		// Trim only when tail is twice the cap, so each byte is copied O(1) times.
		b.dropped += extra
		b.tail = append(b.tail[:0], b.tail[extra:]...)
	}
	return n, nil
}

// String returns head, a note on dropped bytes, and tail.
func (b *capBuffer) String() string {
	dropped, tail := b.dropped, b.tail
	if extra := len(tail) - b.max; extra > 0 {
		dropped, tail = dropped+extra, tail[extra:]
	}
	if dropped == 0 {
		return string(b.head) + string(tail)
	}
	return string(b.head) + "\n[" + strconv.Itoa(dropped) + " bytes of output dropped]\n" + string(tail)
}
