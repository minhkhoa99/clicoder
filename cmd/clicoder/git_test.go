package main

import (
	"bytes"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitInit makes root a git repo with a.txt = "one" committed.
func gitInit(t *testing.T, root string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "t@x"},
		{"config", "user.name", "t"},
		{"config", "core.autocrlf", "false"},
		{"add", "a.txt"},
		{"commit", "-q", "-m", "init"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

func gitEvents(t *testing.T, root string) (kinds []session.EventKind, git []*model.GitState) {
	t.Helper()
	evs, err := session.Read(onlySession(t, root))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range evs {
		kinds = append(kinds, e.Kind)
		if e.Kind == session.KindGit {
			git = append(git, e.Git)
		}
	}
	return kinds, git
}

func TestGitStateLogged(t *testing.T) {
	cfg := testConfig(t)
	gitInit(t, cfg.Root)
	if err := os.WriteFile(filepath.Join(cfg.Root, "a.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := &fakeProvider{resps: []model.Response{answer("ok"), answer("ok")}}
	if err := run(context.Background(), cfg, term("hi\n", &bytes.Buffer{}), p); err != nil {
		t.Fatal(err)
	}
	kinds, git := gitEvents(t, cfg.Root)
	if len(git) != 1 || git[0].Head == "" || !strings.Contains(string(git[0].Patch), "+two") {
		t.Fatalf("git events %+v", git)
	}
	if kinds[0] != session.KindStart || kinds[1] != session.KindGit || kinds[2] != session.KindUser {
		t.Fatalf("event order %v", kinds)
	}
	cfg.Resume = sessionID(t, cfg.Root)
	if err := run(context.Background(), cfg, term("more\n", &bytes.Buffer{}), p); err != nil {
		t.Fatal(err)
	}
	if _, git = gitEvents(t, cfg.Root); len(git) != 1 {
		t.Fatalf("resume logged git state again: %d", len(git))
	}
}

func TestNoGitStateOutsideRepo(t *testing.T) {
	cfg := testConfig(t)
	p := &fakeProvider{resps: []model.Response{answer("ok")}}
	if err := run(context.Background(), cfg, term("hi\n", &bytes.Buffer{}), p); err != nil {
		t.Fatal(err)
	}
	if _, git := gitEvents(t, cfg.Root); len(git) != 0 {
		t.Fatalf("git events %v", git)
	}
}
