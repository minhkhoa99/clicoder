package tui

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeConsole struct {
	evs         chan []Event
	mu          sync.Mutex
	out         bytes.Buffer
	restored    bool
	panicOnRead bool
}

func newFake() *fakeConsole { return &fakeConsole{evs: make(chan []Event, 64)} }

func (c *fakeConsole) send(evs ...Event)           { c.evs <- evs }
func (c *fakeConsole) Size() (w, h int, err error) { return 80, 24, nil }
func (c *fakeConsole) Restore() error              { c.restored = true; return nil }

func (c *fakeConsole) Read() ([]Event, error) {
	if c.panicOnRead {
		panic("boom")
	}
	evs, ok := <-c.evs
	if !ok {
		return nil, io.EOF
	}
	return evs, nil
}

func (c *fakeConsole) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.out.Write(p)
}

func (c *fakeConsole) output() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.out.String()
}

func typeEvents(s string) []Event {
	var evs []Event
	for _, r := range s {
		evs = append(evs, Event{Key: KeyRune, Rune: r})
	}
	return evs
}

func noEnv(string) string { return "" }

func TestRunEchoAndQuit(t *testing.T) {
	c, home := newFake(), t.TempDir()
	c.send(typeEvents("hi")...)
	c.send(key(KeyEnter, 0))
	ctrlC := Event{Key: KeyRune, Rune: 'c', Mod: ModCtrl}
	c.send(ctrlC, ctrlC)
	o := Options{Model: "m", Cwd: "/p", Home: home, Getenv: noEnv}
	err := run(context.Background(), c, o, func() time.Time { return t0 })
	out := c.output()
	if err != nil || !c.restored || !strings.HasPrefix(out, "\x1b[?1049h") ||
		!strings.HasSuffix(out, "\x1b[?1049l") || !strings.Contains(out, "hi") {
		t.Fatalf("err %v restored %v out %q", err, c.restored, out)
	}
	h, _ := loadHistory(filepath.Join(home, ".clicoder", "history.jsonl"), "/p")
	if !slices.Equal(h, []string{"hi"}) {
		t.Fatal("history not saved", h)
	}
}

func TestRunLoadsHistory(t *testing.T) {
	c, home := newFake(), t.TempDir()
	must(t, appendHistory(filepath.Join(home, ".clicoder", "history.jsonl"), "/p", "earlier"))
	c.send(key(KeyUp, 0), key(KeyEnter, 0))
	close(c.evs)
	_ = run(context.Background(), c, Options{Cwd: "/p", Home: home, Getenv: noEnv}, time.Now)
	if n := countLines(t, filepath.Join(home, ".clicoder", "history.jsonl")); n != 2 {
		t.Fatal("history entry not recalled and sent:", n)
	}
}

func TestRunRestoresOnPanic(t *testing.T) {
	c := newFake()
	c.panicOnRead = true
	defer func() {
		if recover() == nil {
			t.Fatal("panic swallowed")
		}
		if !c.restored || !strings.HasSuffix(c.output(), "\x1b[?1049l") {
			t.Fatal("terminal not restored")
		}
	}()
	_ = run(context.Background(), c, Options{Getenv: noEnv}, time.Now)
}

func TestRunReadErrorRestores(t *testing.T) {
	c := newFake()
	close(c.evs)
	if err := run(context.Background(), c, Options{Getenv: noEnv}, time.Now); !errors.Is(err, io.EOF) || !c.restored {
		t.Fatal(err, c.restored)
	}
}

func TestRunCtxCancel(t *testing.T) {
	c := newFake()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := run(ctx, c, Options{Getenv: noEnv}, time.Now); err != nil || !c.restored {
		t.Fatal(err, c.restored)
	}
}

func TestRunResizeRepaintsFully(t *testing.T) {
	c := newFake()
	c.send(Event{Key: KeyResize, W: 80, H: 24})
	close(c.evs)
	_ = run(context.Background(), c, Options{Getenv: noEnv}, time.Now)
	if n := strings.Count(c.output(), "\x1b[2J"); n != 2 {
		t.Fatal("full repaints:", n)
	}
}

func TestRunLoadsCommands(t *testing.T) {
	c, home := newFake(), t.TempDir()
	writeCmd(t, home, "hi.md", "---\ndescription: greet\n---\nSay hello.")
	writeCmd(t, home, "help.md", "mine")
	c.send(typeEvents("/hi")...)
	c.send(key(KeyEnter, 0))
	close(c.evs)
	_ = run(context.Background(), c, Options{Cwd: "/p", Home: home, Getenv: noEnv}, func() time.Time { return t0 })
	out := c.output()
	if !strings.Contains(out, "Say hello.") || !strings.Contains(out, "custom command /help is shadowed") {
		t.Fatalf("%q", out)
	}
	h, _ := loadHistory(filepath.Join(home, ".clicoder", "history.jsonl"), "/p")
	if !slices.Equal(h, []string{"/hi"}) {
		t.Fatal(h)
	}
}

func TestRunNeedFiles(t *testing.T) {
	c, proj := newFake(), t.TempDir()
	touch(t, proj, "zebra.go")
	c.send(typeEvents("@")...)
	close(c.evs)
	_ = run(context.Background(), c, Options{Cwd: proj, Getenv: noEnv}, time.Now)
	if !strings.Contains(c.output(), "@zebra.go") {
		t.Fatalf("%q", c.output())
	}
}
