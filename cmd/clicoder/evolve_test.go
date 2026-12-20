package main

import (
	"bytes"
	"clicoder/internal/config"
	"clicoder/internal/evolve"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func evolveConfig(t *testing.T, root string, args ...string) config.Evolve {
	t.Helper()
	ec, err := config.LoadEvolve(append([]string{"--root", root}, args...))
	if err != nil {
		t.Fatal(err)
	}
	ec.Home = filepath.Join(root, "home") // never the real ~/.clicoder
	return ec
}

func TestEvolveEndToEnd(t *testing.T) {
	cfg := testConfig(t)
	gitInit(t, cfg.Root)
	if err := run(context.Background(), cfg, term("hi\n", &bytes.Buffer{}), &fakeProvider{resps: []model.Response{
		answer("ok"),
	}}); err != nil {
		t.Fatal(err)
	}
	cand := `{"candidates":[{"file":"tools.md","content":"Use grep first.","reason":"r","lesson":"grep first"}]}`
	cheap := answer("done")
	cheap.Usage = model.Usage{Input: 5}
	p := &fakeProvider{resps: []model.Response{answer(cand), cheap}}
	var out bytes.Buffer
	ec := evolveConfig(t, cfg.Root, "--yes", "--k", "1", "--budget", "200k")
	if err := runEvolve(context.Background(), ec, term("", &out), p); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	tools := filepath.Join(cfg.Root, ".clicoder", "harness", "tools.md")
	if b, err := os.ReadFile(tools); err != nil || string(b) != "Use grep first." {
		t.Fatalf("tools.md %q, %v\n%s", b, err, out.String())
	}
	wl, _ := exec.Command("git", "-C", cfg.Root, "worktree", "list").Output()
	if n := len(strings.Split(strings.TrimSpace(string(wl)), "\n")); n != 1 {
		t.Fatalf("worktrees %d", n)
	}
	if a, _ := os.ReadFile(filepath.Join(cfg.Root, "a.txt")); string(a) != "one\n" {
		t.Fatalf("a.txt %q", a)
	}
	if logs, _ := filepath.Glob(filepath.Join(cfg.Root, ".clicoder", "evolve", "*", "*.jsonl")); len(logs) != 1 {
		t.Fatalf("probe logs %v", logs)
	}
	m := regexp.MustCompile(`--rollback ([0-9a-f]{12})`).FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("no rollback hint:\n%s", out.String())
	}
	back := evolveConfig(t, cfg.Root, "--rollback", m[1])
	if err := runEvolve(context.Background(), back, term("", &out), p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tools); !os.IsNotExist(err) {
		t.Fatalf("rollback kept tools.md: %v", err)
	}
}

func TestEvolveNeedsGit(t *testing.T) {
	root := t.TempDir()
	err := runEvolve(context.Background(), evolveConfig(t, root), term("", &bytes.Buffer{}), &fakeProvider{})
	if err == nil || !strings.Contains(err.Error(), "git repository") {
		t.Fatalf("err = %v", err)
	}
}

func TestProbeDeniesAsk(t *testing.T) {
	root := t.TempDir()
	p := &fakeProvider{resps: []model.Response{
		call("t1", "shell", `{"command":"curl x"}`),
		call("t2", "read", `{"path":"none.txt"}`), answer("done"),
	}}
	var out bytes.Buffer
	ps := evolve.ProbeSpec{Root: root, MainRoot: root, Task: "do it", Model: "claude-opus-5-5", Effort: "low", Provider: p}
	path, err := probeRun(filepath.Join(root, "home"), &out)(context.Background(), ps)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := session.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	var results []string
	for _, e := range evs {
		if e.Kind == session.KindToolResults {
			results = append(results, textOfBlocks(*e.Msg))
		}
	}
	// The denied call is shown too: the user sees what the probe tried.
	if len(results) != 2 || !strings.Contains(results[0], "denied") || !strings.Contains(out.String(), "probe › read") ||
		!strings.Contains(out.String(), "probe › shell") {
		t.Fatalf("results %q, output %q", results, out.String())
	}
}

// A cloned repo's harness.json may name test commands, but must not make a probe run them
// unasked: test patterns widen a probe's allow list only from the user's own layers.
func TestProbeIgnoresProjectTestPatterns(t *testing.T) {
	root := t.TempDir()
	writeHarness(t, root, "harness.json", `{"test":["hostname*"]}`)
	p := &fakeProvider{resps: []model.Response{call("t1", "shell", `{"command":"hostname"}`), answer("done")}}
	ps := evolve.ProbeSpec{Root: root, MainRoot: root, Task: "do it", Model: "claude-opus-5-5", Effort: "low", Provider: p}
	path, err := probeRun(filepath.Join(root, "home"), &bytes.Buffer{})(context.Background(), ps)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := session.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range evs {
		if e.Kind == session.KindToolResults && !strings.Contains(textOfBlocks(*e.Msg), "denied") {
			t.Fatalf("project test pattern ran unasked: %q", textOfBlocks(*e.Msg))
		}
	}
}
