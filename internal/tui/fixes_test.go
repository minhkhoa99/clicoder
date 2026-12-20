package tui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHistorySlashEntryKeepsBrowsing(t *testing.T) {
	s := st()
	s.Input = Editor{Hist: []string{"older", "/exit"}, HistPos: 2}
	s, _ = press(s, KeyUp, 0)
	if s.Input.Text() != "/exit" || s.Pop.Kind != PopNone {
		t.Fatal(s.Input.Text(), s.Pop.Kind)
	}
	if s, _ = press(s, KeyUp, 0); s.Input.Text() != "older" {
		t.Fatal("↑ must keep browsing past a /entry:", s.Input.Text())
	}
}

func TestPaletteCustomKeepsDraft(t *testing.T) {
	s := withCustom(st(), Item{Name: "deploy", Prompt: "Deploy it.", Kind: ItemCustom},
		Item{Name: "review", Prompt: "Review $ARGUMENTS.", Kind: ItemCustom})
	s, _ = typeIn(s, "my draft")
	ctrlP := Event{Key: KeyRune, Rune: 'p', Mod: ModCtrl}
	s, _ = Update(s, ctrlP, t0)
	s, ef := enter(s, "deploy")
	if ef.Submit != "Deploy it." || s.Input.Text() != "my draft" || !slices.Contains(s.Input.Hist, "/deploy") {
		t.Fatalf("%+v %q %q", ef, s.Input.Text(), s.Input.Hist)
	}
	s, _ = Update(s, ctrlP, t0)
	s, _ = enter(s, "review")
	if s.Input.Text() != "/review " || !slices.Contains(s.Input.Hist, "my draft") {
		t.Fatalf("draft must go to history before the fill: %q %q", s.Input.Text(), s.Input.Hist)
	}
}

func TestListFilesSkipsUnreadableDir(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "a.go", "locked/x.go", "z.go")
	locked := filepath.Join(root, "locked")
	must(t, os.Chmod(locked, 0))
	defer func() { _ = os.Chmod(locked, 0o755) }()
	if _, err := os.ReadDir(locked); err == nil {
		t.Skip("cannot make a folder unreadable here (Windows or root)")
	}
	if got := walkFiles(root, 100); !slices.Equal(got, []string{"a.go", "z.go"}) {
		t.Fatal(got)
	}
}

func TestParseCommandBOM(t *testing.T) {
	it := parseCommand("r", "\uFEFF---\r\ndescription: d\r\n---\r\nbody")
	if it.Desc != "d" || it.Prompt != "body" {
		t.Fatalf("%+v", it)
	}
}

func TestFilePopupShowsPathEnd(t *testing.T) {
	long := "internal/some/deeply/nested/package/with/a/long/path/handler_test.go"
	s := withFiles(chatWith(""), []string{long})
	s, _ = typeIn(s, "@hand")
	f := View(s, t0)
	if rowOf(f, "handler_test.go") < 0 {
		t.Fatalf("the file name must show\n%s", f)
	}
}

func TestRunEditorSurvivesCancel(t *testing.T) {
	c := newFake()
	c.send(Event{Key: KeyRune, Rune: 'p', Mod: ModCtrl})
	c.send(typeEvents("editor")...)
	c.send(key(KeyEnter, 0))
	ctx, cancel := context.WithCancel(context.Background())
	var editErr error
	o := Options{Getenv: noEnv, edit: func(ectx context.Context, _ string) (string, error) {
		cancel() // an interrupt meant for the editor reaches us too
		editErr = ectx.Err()
		return "kept", nil
	}}
	_ = run(ctx, c, o, time.Now)
	if editErr != nil {
		t.Fatal("the editor must not be killed by our cancel:", editErr)
	}
	if !strings.Contains(c.output(), "<resumed>") {
		t.Fatal("console must be resumed")
	}
}
