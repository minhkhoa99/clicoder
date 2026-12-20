package main

import (
	"bufio"
	"clicoder/internal/model"
	"clicoder/internal/ui"
	"context"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// blockingProvider blocks its first call until cancelled and reports when it started.
type blockingProvider struct {
	fakeProvider
	started chan struct{}
	calls   int
}

func (b *blockingProvider) Stream(ctx context.Context, r model.Request, onText func(string)) (model.Response, error) {
	b.calls++
	if b.calls == 1 {
		close(b.started)
		<-ctx.Done()
		return model.Response{}, ctx.Err()
	}
	return b.fakeProvider.Stream(ctx, r, onText)
}

// Two Ctrl+C during a turn cancel the turn; the spare one must not end the REPL later.
func TestSecondCtrlCDuringTurnKeepsREPL(t *testing.T) {
	cfg := testConfig(t)
	p := &blockingProvider{fakeProvider: fakeProvider{resps: []model.Response{answer("ok")}}, started: make(chan struct{})}
	var out strings.Builder
	in, feed := io.Pipe()
	term := &ui.Prompter{In: bufio.NewReader(in), Out: &out}
	a, w, err := build(cfg, wiring{Out: term.Out, Approver: term, Sink: ui.Printer{Out: term.Out}}, p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	sig := make(chan os.Signal, 2)
	go func() {
		_, _ = feed.Write([]byte("q1\n"))
		<-p.started
		sig <- os.Interrupt
		sig <- os.Interrupt
		time.Sleep(300 * time.Millisecond) // the next line arrives after the turn has ended
		_, _ = feed.Write([]byte("q2\n"))
		_ = feed.Close()
	}()
	if err := (replState{agent: a, term: term, cfg: cfg, sig: sig}).loop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if p.calls != 2 {
		t.Fatalf("provider calls %d, want 2 (q2 must still run); output %q", p.calls, out.String())
	}
}

func TestResumeKeepsSessionEffort(t *testing.T) {
	cfg := testConfig(t)
	cfg.Effort = "low"
	first := &fakeProvider{resps: []model.Response{answer("ok")}}
	if err := run(context.Background(), cfg, term("hi\n", &strings.Builder{}), first); err != nil {
		t.Fatal(err)
	}
	resumed := testConfigAt(t, cfg.Root, "--resume", sessionID(t, cfg.Root))
	p := &fakeProvider{resps: []model.Response{answer("ok")}}
	if err := run(context.Background(), resumed, term("again\n", &strings.Builder{}), p); err != nil {
		t.Fatal(err)
	}
	if p.reqs[0].Effort != "low" {
		t.Fatalf("resumed effort %q, want the session's \"low\"", p.reqs[0].Effort)
	}
	changed := testConfigAt(t, cfg.Root, "--resume", sessionID(t, cfg.Root), "--model", "claude-sonnet-5-5")
	err := run(context.Background(), changed, term("", &strings.Builder{}), &fakeProvider{})
	if err == nil || !strings.Contains(err.Error(), "claude-opus-5-5") {
		t.Fatalf("explicit model change on resume: err = %v", err)
	}
}
