package main

import (
	"bufio"
	"bytes"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"clicoder/internal/ui"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// editThenType edits a file the moment the user "types", after clicoder has started.
type editThenType struct {
	path string
	r    io.Reader
	done bool
}

func (e *editThenType) Read(p []byte) (int, error) {
	if !e.done {
		e.done = true
		time.Sleep(500 * time.Millisecond) // clicoder has long finished starting
		if err := os.WriteFile(e.path, []byte("three\n"), 0o644); err != nil {
			return 0, err
		}
	}
	return e.r.Read(p)
}

// The code state is the one the first task runs on, not the one at launch.
func TestGitStateTakenAtFirstTask(t *testing.T) {
	cfg := testConfig(t)
	gitInit(t, cfg.Root)
	in := &editThenType{path: filepath.Join(cfg.Root, "a.txt"), r: strings.NewReader("hi\n")}
	pr := &ui.Prompter{In: bufio.NewReader(in), Out: &bytes.Buffer{}}
	if err := run(context.Background(), cfg, pr, &fakeProvider{resps: []model.Response{answer("ok")}}); err != nil {
		t.Fatal(err)
	}
	if _, git := gitEvents(t, cfg.Root); len(git) != 1 || !strings.Contains(string(git[0].Patch), "+three") {
		t.Fatalf("git state %+v", git)
	}
}

func TestGitStateSubdirNote(t *testing.T) {
	cfg := testConfig(t)
	gitInit(t, cfg.Root)
	sub := testConfigAt(t, filepath.Join(cfg.Root, "svc"))
	_ = os.MkdirAll(sub.Root, 0o755)
	var out bytes.Buffer
	if err := run(context.Background(), sub, term("hi\n", &out), &fakeProvider{resps: []model.Response{
		answer("ok"),
	}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "note: code state not recorded") {
		t.Fatalf("output %q", out.String())
	}
	if evs, _ := session.Read(onlySession(t, sub.Root)); len(evs) == 0 {
		t.Fatal("no session")
	}
}
