package evolve

import (
	"bytes"
	"clicoder/internal/model"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvolveAdoptsWinner(t *testing.T) {
	root := evolveRepo(t, nil)
	p := &scriptProvider{first: candidates(candA, candB)}
	f := &fakeProbe{stats: map[string]TurnStats{
		"A": {Status: "done", Usage: model.Usage{Input: 30000}, Steps: 6, Test: model.TestPass},
		"B": {Status: "done", Usage: model.Usage{Input: 60000}, Steps: 6, Test: model.TestPass},
	}}
	var out bytes.Buffer
	if err := Run(context.Background(), opts(root), deps(p, f, &out)); err != nil {
		t.Fatal(err)
	}
	if harnessFile(root, "tools.md") != "A" || !strings.Contains(harnessFile(root, "lessons.md"), "la") {
		t.Fatalf("tools %q lessons %q\n%s", harnessFile(root, "tools.md"), harnessFile(root, "lessons.md"), out.String())
	}
	if hist, _ := os.ReadDir(filepath.Join(root, ".clicoder", "harness", "history")); len(hist) != 2 {
		t.Fatalf("history %v", hist)
	}
	if s := out.String(); !strings.Contains(s, "✓") || !strings.Contains(s, "--rollback") || !strings.Contains(s, "+ A") {
		t.Fatalf("output:\n%s", s)
	}
	logs, _ := filepath.Glob(filepath.Join(root, ".clicoder", "evolve", "*", "*.jsonl"))
	if len(logs) != 2 {
		t.Fatalf("probe logs %v", logs)
	}
}

func TestEvolveNoWinner(t *testing.T) {
	root := evolveRepo(t, nil)
	fail := TurnStats{Status: "done", Usage: model.Usage{Input: 100}, Steps: 1, Test: model.TestFail}
	f := &fakeProbe{stats: map[string]TurnStats{"A": fail, "B": fail}}
	var out bytes.Buffer
	p := &scriptProvider{first: candidates(candA, candB)}
	if err := Run(context.Background(), opts(root), deps(p, f, &out)); err != nil {
		t.Fatal(err)
	}
	if harnessFile(root, "tools.md") != "<missing>" || !strings.Contains(out.String(), "harness unchanged") {
		t.Fatalf("tools %q, output:\n%s", harnessFile(root, "tools.md"), out.String())
	}
}

func TestEvolveConfirmNo(t *testing.T) {
	root := evolveRepo(t, nil)
	f := &fakeProbe{stats: map[string]TurnStats{"A": {Status: "done", Usage: model.Usage{Input: 1}, Test: model.TestPass}}}
	var asked []string
	d := deps(&scriptProvider{first: candidates(candA)}, f, &bytes.Buffer{})
	d.Confirm = func(q string) (bool, error) { asked = append(asked, q); return false, nil }
	o := opts(root)
	o.Yes = false
	if err := Run(context.Background(), o, d); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || !strings.Contains(asked[0], "tools.md") || harnessFile(root, "tools.md") != "<missing>" {
		t.Fatalf("asked %q, tools %q", asked, harnessFile(root, "tools.md"))
	}
}

func TestNotReplayableNoTokens(t *testing.T) {
	tests := []struct {
		name string
		root func(t *testing.T) string
		want string
	}{
		{"no git state", func(t *testing.T) string {
			return evolveRepo(t, func(*model.GitState) *model.GitState { return nil })
		}, "replay"},
		{"too large", func(t *testing.T) string {
			return evolveRepo(t, func(*model.GitState) *model.GitState { return &model.GitState{Head: "x", TooLarge: true} })
		}, "replay"},
		{"head gone", func(t *testing.T) string {
			return evolveRepo(t, func(*model.GitState) *model.GitState {
				return &model.GitState{Head: strings.Repeat("0", 40)}
			})
		}, "replay"},
		{"not a repo", func(t *testing.T) string { return t.TempDir() }, "git repository"},
	}
	for _, tt := range tests {
		p, f := &scriptProvider{first: candidates(candA)}, &fakeProbe{}
		err := Run(context.Background(), opts(tt.root(t)), deps(p, f, &bytes.Buffer{}))
		if err == nil || !strings.Contains(err.Error(), tt.want) || p.calls != 0 || len(f.roots) != 0 {
			t.Errorf("%s: err %v, model calls %d, probes %d", tt.name, err, p.calls, len(f.roots))
		}
	}
}

func TestBudgetSplitAndCap(t *testing.T) {
	root := evolveRepo(t, nil)
	p := &scriptProvider{first: candidates(candA, candB), then: model.Usage{Input: 15000}}
	p.first.Usage = model.Usage{Input: 20000}
	f := &fakeProbe{loop: true}
	o := opts(root)
	o.Budget = 100000
	if err := Run(context.Background(), o, deps(p, f, &bytes.Buffer{})); err != nil {
		t.Fatal(err)
	}
	if len(f.roots) != 2 || p.spent > o.Budget+15000 || p.spent < o.Budget-15000 {
		t.Fatalf("probes %d, spent %d of %d", len(f.roots), p.spent, o.Budget)
	}
	p, f = &scriptProvider{first: candidates(candA, candB)}, &fakeProbe{}
	o.Budget = 50000
	p.first.Usage = model.Usage{Input: 20000}
	if err := Run(context.Background(), o, deps(p, f, &bytes.Buffer{})); !errors.Is(err, ErrBudget) || len(f.roots) != 0 {
		t.Fatalf("err %v, probes %d", err, len(f.roots))
	}
}

func TestProbeWorktreeRemoved(t *testing.T) {
	root := evolveRepo(t, nil)
	if err := os.MkdirAll(filepath.Join(root, ".clicoder", "harness"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(root, ".clicoder", "harness", "system.md"), []byte("MAIN"), 0o644)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := &fakeProbe{hook: func(ps ProbeSpec) error {
		_ = os.WriteFile(filepath.Join(ps.Root, "x.txt"), []byte("x"), 0o644)
		cancel()
		return ctx.Err()
	}}
	o := opts(root)
	o.K = 1
	err := Run(ctx, o, deps(&scriptProvider{first: candidates(candA, candB)}, f, &bytes.Buffer{}))
	if !errors.Is(err, context.Canceled) || len(f.roots) != 1 {
		t.Fatalf("err %v, probes %d", err, len(f.roots))
	}
	if f.seen[0] != "two\n|A|MAIN" {
		t.Fatalf("worktree held %q", f.seen[0])
	}
	if _, err := os.Stat(f.roots[0]); !os.IsNotExist(err) {
		t.Fatalf("worktree left: %v", err)
	}
	if n := len(strings.Split(strings.TrimSpace(git(t, root, "worktree", "list")), "\n")); n != 1 {
		t.Fatalf("worktrees %d", n)
	}
	if _, err := os.Stat(filepath.Join(root, "x.txt")); err == nil {
		t.Fatal("probe wrote into the user's tree")
	}
	if harnessFile(root, "system.md") != "MAIN" || harnessFile(root, "tools.md") != "<missing>" {
		t.Fatal("main harness changed")
	}
}

func TestRollbackCommand(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".clicoder", "harness")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "tools.md"), []byte("old"), 0o644)
	h, err := Snapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "tools.md"), []byte("new"), 0o644)
	var out bytes.Buffer
	if err := Rollback(Options{Root: root}, h, &out); err != nil || harnessFile(root, "tools.md") != "old" {
		t.Fatalf("err %v, tools %q", err, harnessFile(root, "tools.md"))
	}
	if !strings.Contains(out.String(), h) {
		t.Fatalf("output %q", out.String())
	}
}
