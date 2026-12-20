package main

import (
	"bytes"
	"clicoder/internal/ui"
	"context"
	"os"
	"testing"
)

// Ctrl+C while the code state is read returns to the prompt instead of hanging.
func TestGitStateCtrlC(t *testing.T) {
	cfg := testConfig(t)
	gitInit(t, cfg.Root)
	var out bytes.Buffer
	pr := term("", &out)
	a, w, err := build(cfg, wiring{Out: pr.Out, Approver: pr, Sink: ui.Printer{Out: pr.Out}}, &fakeProvider{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	sig := make(chan os.Signal, 1)
	sig <- os.Interrupt
	r := replState{agent: a, term: pr, cfg: cfg, sig: sig}
	if r.logGit(context.Background()) {
		t.Fatal("Ctrl+C did not stop reading the code state")
	}
	if _, git := gitEvents(t, cfg.Root); len(git) != 0 {
		t.Fatalf("logged %v", git)
	}
}
