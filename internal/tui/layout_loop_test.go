package tui

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"
)

func TestExpiryNotice(t *testing.T) {
	l := &loop{clock: func() time.Time { return t0 }}
	s := State{Notice: "x", NoticeAt: t0.Add(-noticeFor + 50*time.Millisecond)}
	s.QuitAt = t0.Add(time.Hour)
	select {
	case <-l.expiry(s):
	case <-time.After(time.Second):
		t.Fatal("no repaint when the notice must hide")
	}
	s.NoticeAt, s.QuitAt = t0.Add(-noticeFor), time.Time{}
	if l.expiry(s) != nil {
		t.Fatal("an expired notice needs no timer")
	}
}

func TestApplyStampsEditorNotice(t *testing.T) {
	l := &loop{
		c: newFake(), clock: func() time.Time { return t0 },
		edit: func(context.Context, string) (string, error) { return "", errors.New("boom") },
	}
	s, _ := l.apply(context.Background(), homeAt(80, 24), append(typeEvents("/editor"), key(KeyEnter, 0)))
	if s.Notice != "editor: boom" || s.NoticeAt != t0 {
		t.Fatal(s.Notice, s.NoticeAt)
	}
}

// waitGrow waits for the output to grow past n bytes.
func waitGrow(c *fakeConsole, n int, d time.Duration) bool {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if len(c.output()) > n {
			return true
		}
	}
	return false
}

func TestResizePaintsOnceSettled(t *testing.T) {
	c := newFake()
	errc := make(chan error, 1)
	go func() { errc <- run(context.Background(), c, Options{Getenv: noEnv, settle: time.Hour}, time.Now) }()
	if !waitGrow(c, 0, 2*time.Second) {
		t.Fatal("no first frame")
	}
	time.Sleep(50 * time.Millisecond)
	n := len(c.output())
	c.send(Event{Key: KeyResize, W: 100, H: 30}, Event{Key: KeyResize, W: 101, H: 30})
	if waitGrow(c, n, 200*time.Millisecond) {
		t.Fatal("painted while the resize had not settled")
	}
	c.send(typeEvents("a")...) // a key paints at once, at the new size
	if !waitGrow(c, n, 2*time.Second) {
		t.Fatal("a key after a resize did not paint")
	}
	close(c.evs)
	if err := <-errc; !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
}

func TestResizePaintsAfterSettle(t *testing.T) {
	c := newFake()
	errc := make(chan error, 1)
	go func() {
		errc <- run(context.Background(), c, Options{Getenv: noEnv, settle: 20 * time.Millisecond}, time.Now)
	}()
	if !waitGrow(c, 0, 2*time.Second) {
		t.Fatal("no first frame")
	}
	time.Sleep(50 * time.Millisecond)
	n := len(c.output())
	c.send(Event{Key: KeyResize, W: 100, H: 30})
	if !waitGrow(c, n, 2*time.Second) {
		t.Fatal("no repaint after the resize settled")
	}
	close(c.evs)
	if err := <-errc; !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
}
