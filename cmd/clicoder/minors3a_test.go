package main

import (
	"clicoder/internal/model"
	"clicoder/internal/tui"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// gateProvider blocks every call until release is closed.
type gateProvider struct {
	entered, release chan struct{}
	once             sync.Once
}

func (g *gateProvider) Stream(context.Context, model.Request, func(string)) (model.Response, error) {
	g.once.Do(func() { close(g.entered) })
	<-g.release
	return answer("ok"), nil
}

// Quitting must not close the session log under a turn that has not stopped yet.
func TestCloseWaitsForTurn(t *testing.T) {
	g := &gateProvider{entered: make(chan struct{}), release: make(chan struct{})}
	b := &tuiBackend{cfg: testConfig(t), p: g}
	done := make(chan struct{})
	go func() {
		b.Turn(context.Background(), "q", model.PermAsk, func(tui.AgentEvent) {})
		close(done)
	}()
	<-g.entered
	if err := b.closeWithin(20 * time.Millisecond); !errors.Is(err, errTurnRunning) {
		t.Fatal("closed under a running turn:", err)
	}
	close(g.release)
	<-done
	if err := b.close(); err != nil {
		t.Fatal(err)
	}
}

func TestCloseErrNotRepeated(t *testing.T) {
	b := &tuiBackend{closeErr: errors.New("disk gone")}
	b.Reset()
	b.Reset()
	if err := b.close(); err == nil || err.Error() != "disk gone" {
		t.Fatalf("%q", err)
	}
	if err := b.close(); err != nil {
		t.Fatal("reported twice:", err)
	}
}

// cancelOnce cancels the turn at its first call (the compaction), then answers.
type cancelOnce struct {
	fakeProvider
	cancel context.CancelFunc
}

func (c *cancelOnce) Stream(ctx context.Context, r model.Request, on func(string)) (model.Response, error) {
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
		return model.Response{}, ctx.Err()
	}
	return c.fakeProvider.Stream(ctx, r, on)
}

// A plan note that never reached the log is sent again with the next turn.
func TestModeNoteResentAfterLostTurn(t *testing.T) {
	b, root := newBackend(t, &fakeProvider{resps: []model.Response{answer("ok")}})
	var e events
	b.Turn(context.Background(), "a", model.PermAsk, e.emit)
	ctx, cancel := context.WithCancel(context.Background())
	b.a.Provider = &cancelOnce{fakeProvider: fakeProvider{resps: []model.Response{answer("ok")}}, cancel: cancel}
	b.a.Cfg.Window, b.a.Used = 1_000_000, 900_000 // the next turn compacts first, and is cancelled there
	if end := b.Turn(ctx, "b", model.PermPlan, e.emit); end.Note != "[cancelled]" {
		t.Fatalf("%+v", end)
	}
	b.Turn(context.Background(), "c", model.PermPlan, e.emit)
	got := userTexts(t, root)
	if last := got[len(got)-1]; !strings.HasPrefix(last, "[Plan mode: read-only.") {
		t.Fatalf("%q", got)
	}
}
