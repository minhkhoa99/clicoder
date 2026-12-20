package main

import (
	"bufio"
	"clicoder/internal/session"
	"clicoder/internal/ui"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSubcommand(t *testing.T) {
	tests := []struct {
		args          []string
		sub, id, rest string
	}{
		{nil, "", "", ""},
		{[]string{"--yes"}, "", "", "--yes"},
		{[]string{"resume"}, "resume", "", ""},
		{[]string{"resume", "abc", "--yes"}, "resume", "abc", "--yes"},
		{[]string{"fork", "--quiet"}, "fork", "", "--quiet"},
	}
	for _, tt := range tests {
		sc, rest := subcommand(tt.args)
		if sc.Name != tt.sub || sc.ID != tt.id || strings.Join(rest, " ") != tt.rest {
			t.Errorf("%v: got %+v %v", tt.args, sc, rest)
		}
	}
}

func TestPickList(t *testing.T) {
	at := time.Date(2026, 12, 20, 9, 5, 0, 0, time.UTC)
	got := pickList([]session.Summary{{ID: "x", At: at, Model: "m", Task: "fix it\nmore"}}, time.UTC)
	if got != "  1  2026-12-20 09:05  m                  fix it\n" {
		t.Errorf("pickList = %q", got)
	}
}

func TestPickSessionFork(t *testing.T) {
	cfg := testConfig(t)
	dir := sessionDir(cfg)
	w, err := session.Open(dir, "s1")
	if err == nil {
		err = errors.Join(w.Append(session.Event{Kind: session.KindStart, Start: &session.Start{Model: "m"}}), w.Close())
	}
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	term := &ui.Prompter{In: bufio.NewReader(strings.NewReader("1\n")), Out: &out}
	id, err := pickSession(context.Background(), subCmd{Name: "fork"}, dir, term)
	if err != nil || id == "" || id == "s1" {
		t.Fatalf("fork = %q, %v", id, err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if len(files) != 2 || !slices.Contains(files, filepath.Join(dir, id+".jsonl")) {
		t.Errorf("files %v", files)
	}
	_, err = pickSession(context.Background(), subCmd{Name: "resume", ID: `..\x`}, dir, term)
	if !errors.Is(err, errBadSessionID) {
		t.Errorf("path id: %v", err)
	}
	term.In = bufio.NewReader(strings.NewReader("9\n"))
	if _, err := pickSession(context.Background(), subCmd{Name: "resume"}, dir, term); !errors.Is(err, errBadPick) {
		t.Errorf("bad pick: %v", err)
	}
}
