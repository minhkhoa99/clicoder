// Fakes and fixtures for run_test.go.
package evolve

import (
	"bytes"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"clicoder/internal/tool"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// scriptProvider answers the reflect request first, then every probe request with then.
type scriptProvider struct {
	mu    sync.Mutex
	first model.Response
	then  model.Usage
	calls int
	spent int
}

func (s *scriptProvider) Stream(_ context.Context, _ model.Request, _ func(string)) (model.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	resp := reply("ok", s.then)
	if s.calls == 1 {
		resp = s.first
	}
	s.spent += Weighted(resp.Usage)
	return resp, nil
}

// fakeProbe records what each probe's worktree held and logs the stats set for its tools.md.
type fakeProbe struct {
	stats map[string]TurnStats
	loop  bool // spend the probe's budget until the provider refuses
	child bool // also log a subagent session, linked from the probe's log
	hook  func(ps ProbeSpec) error
	roots []string
	seen  []string // a.txt | tools.md | system.md in the worktree
}

func (f *fakeProbe) run(ctx context.Context, ps ProbeSpec) (string, error) {
	rd := func(rel string) string { b, _ := os.ReadFile(filepath.Join(ps.Root, rel)); return string(b) }
	tools := rd(".clicoder/harness/tools.md")
	f.roots = append(f.roots, ps.Root)
	f.seen = append(f.seen, rd("a.txt")+"|"+tools+"|"+rd(".clicoder/harness/system.md"))
	for f.loop {
		if _, err := ps.Provider.Stream(ctx, model.Request{}, nil); err != nil {
			break
		}
	}
	if f.hook != nil {
		if err := f.hook(ps); err != nil {
			return "", err
		}
	}
	dir, evs := filepath.Join(ps.Root, ".clicoder", "sessions"), logEvents(nil, ps.Task, f.stats[tools])
	if f.child {
		if _, err := writeLog(dir, "c1", logEvents(nil, "sub", TurnStats{Status: "done"})); err != nil {
			return "", err
		}
		link := session.Event{Kind: session.KindSubagent, At: at, Link: &session.Link{ID: "c1", Profile: "explore"}}
		evs = append(evs[:2], append([]session.Event{link}, evs[2:]...)...)
	}
	return writeLog(dir, "p", evs)
}

// logEvents is a one-turn session log, with git state when git is not nil.
func logEvents(git *model.GitState, task string, st TurnStats) []session.Event {
	evs := []session.Event{{Kind: session.KindStart, At: at, Start: &session.Start{Model: "m", Effort: "low"}}}
	if git != nil {
		evs = append(evs, session.Event{Kind: session.KindGit, At: at, Git: git})
	}
	return append(evs, userEv(task), endEv(st))
}

func writeLog(dir, id string, evs []session.Event) (string, error) {
	w, err := session.Open(dir, id)
	if err != nil {
		return "", err
	}
	for _, e := range evs {
		err = errors.Join(err, w.Append(e))
	}
	return filepath.Join(dir, id+".jsonl"), errors.Join(err, w.Close())
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

var baseStats = TurnStats{Status: "done", Usage: model.Usage{Input: 50000}, Steps: 10, Test: model.TestPass}

// evolveRepo makes a git repo with a dirty a.txt and one session log; edit changes its git state.
func evolveRepo(t *testing.T, edit func(*model.GitState) *model.GitState) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "a.txt"), []byte("one\n"), 0o644)
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "t@x"},
		{"config", "user.name", "t"},
		{"config", "core.autocrlf", "false"},
		{"add", "a.txt"},
		{"commit", "-q", "-m", "init"},
	} {
		git(t, root, args...)
	}
	_ = os.WriteFile(filepath.Join(root, "a.txt"), []byte("two\n"), 0o644)
	st, err := tool.GitState(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	g := &st
	if edit != nil {
		g = edit(g)
	}
	dir := filepath.Join(root, ".clicoder", "sessions")
	if _, err := writeLog(dir, "s1", logEvents(g, "fix it", baseStats)); err != nil {
		t.Fatal(err)
	}
	return root
}

func candidates(cs ...string) model.Response {
	return reply(`{"candidates":[`+strings.Join(cs, ",")+`]}`, model.Usage{Input: 1000})
}

const (
	candA = `{"file":"tools.md","content":"A","reason":"ra","lesson":"la"}`
	candB = `{"file":"tools.md","content":"B","reason":"rb","lesson":"lb"}`
)

func opts(root string) Options {
	return Options{Root: root, Home: filepath.Join(root, "home"), Last: 1, K: 2, Budget: 200000, Yes: true}
}

func deps(p *scriptProvider, f *fakeProbe, out *bytes.Buffer) Deps {
	return Deps{Provider: p, Probe: f.run, Out: out, Confirm: func(string) (bool, error) { return true, nil }}
}

func harnessFile(root, name string) string {
	b, err := os.ReadFile(filepath.Join(root, ".clicoder", "harness", name))
	if err != nil {
		return "<missing>"
	}
	return string(b)
}
