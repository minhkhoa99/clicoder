package main

import (
	"bytes"
	"clicoder/internal/agent"
	"clicoder/internal/harness"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"clicoder/internal/tool"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func harnessWith(t *testing.T, skills map[string]string) harness.Harness {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, ".clicoder", "harness", "skills")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for n, b := range skills {
		if err := os.WriteFile(filepath.Join(dir, n+".md"), []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h, err := harness.Load("", root)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// A resumed session loads the skill bodies it started with, matching its pinned index.
func TestResumePinsSkillBodies(t *testing.T) {
	root := t.TempDir()
	fresh, err := pin(root, harnessWith(t, map[string]string{"a": "old body"}), nil, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	st := &session.Start{Prefix: &fresh.Prefix, HarnessHash: fresh.Hash}
	evs := []session.Event{{Kind: session.KindStart, Start: st}}
	s, err := pin(root, harnessWith(t, map[string]string{"b": "new body"}), evs, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tl := range s.Tools {
		if sk, ok := tl.(tool.Skill); ok {
			out, err := sk.Run(context.Background(), json.RawMessage(`{"name":"a"}`))
			if err != nil || out != "old body" {
				t.Fatalf("skill a on resume: %q, %v", out, err)
			}
			return
		}
	}
	t.Fatal("no skill tool on resume")
}

func TestSeriesRestored(t *testing.T) {
	c := session.Event{Kind: session.KindCompaction, Msg: &model.Message{}}
	evs := []session.Event{c, {Kind: session.KindUser, Msg: &model.Message{}}, c}
	if got := session.Series(evs); got != 2 {
		t.Fatalf("Series = %d", got)
	}
}

func TestQuietStillWarns(t *testing.T) {
	var out bytes.Buffer
	quietWarn(&out, agent.TurnResult{Warn: "cache prefix changed"})
	if !strings.Contains(out.String(), "cache prefix changed") {
		t.Fatalf("warning hidden: %q", out.String())
	}
}
