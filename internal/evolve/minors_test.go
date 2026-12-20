package evolve

import (
	"bytes"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestRollbackCanBeUndone(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".clicoder", "harness")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "tools.md"), []byte("old"), 0o644)
	h, err := Snapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "tools.md"), []byte("hand edit"), 0o644)
	var out bytes.Buffer
	if err := Rollback(Options{Root: root}, h, &out); err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`--rollback ([0-9a-f]{12})`).FindStringSubmatch(out.String())
	if m == nil || harnessFile(root, "tools.md") != "old" {
		t.Fatalf("output %q, tools %q", out.String(), harnessFile(root, "tools.md"))
	}
	if err := Rollback(Options{Root: root}, m[1], &out); err != nil || harnessFile(root, "tools.md") != "hand edit" {
		t.Fatalf("undo: %v, tools %q", err, harnessFile(root, "tools.md"))
	}
}

func TestAdoptKeepsInheritedLessons(t *testing.T) {
	root := evolveRepo(t, nil)
	global := filepath.Join(root, "home", ".clicoder", "harness")
	_ = os.MkdirAll(global, 0o755)
	_ = os.WriteFile(filepath.Join(global, "lessons.md"), []byte("global lesson\n"), 0o644)
	f := &fakeProbe{stats: map[string]TurnStats{"A": {Status: "done", Usage: model.Usage{Input: 1}, Test: model.TestPass}}}
	var out bytes.Buffer
	if err := Run(context.Background(), opts(root), deps(&scriptProvider{first: candidates(candA)}, f, &out)); err != nil {
		t.Fatal(err)
	}
	if got := harnessFile(root, "lessons.md"); got != "global lesson\nla\n" {
		t.Fatalf("project lessons %q", got)
	}
	if !strings.Contains(out.String(), "--root ") {
		t.Fatalf("undo hint lacks --root:\n%s", out.String())
	}
}

func TestBudgetBelowOneProbeSpendsNothing(t *testing.T) {
	root := evolveRepo(t, nil)
	o := opts(root)
	o.Budget = 10000
	p := &scriptProvider{first: candidates(candA)}
	err := Run(context.Background(), o, deps(p, &fakeProbe{}, &bytes.Buffer{}))
	if !errors.Is(err, ErrBudget) || p.calls != 0 {
		t.Fatalf("err %v, model calls %d", err, p.calls)
	}
}

func TestParseCandidatesBracesInProse(t *testing.T) {
	for _, text := range []string{
		"```json\n" + oneCandidate + "\n```\nThis keeps `{}` usage low.",
		"Use {braces} sparingly. " + oneCandidate,
	} {
		if cs, warns := parseCandidates(text, 2); len(cs) != 1 {
			t.Errorf("%q: %d candidates, %q", text, len(cs), warns)
		}
	}
}

func TestDiffCRLF(t *testing.T) {
	if got := Diff("a\r\nb\r\n", "a\nb\n"); got != "  a\n  b\n" {
		t.Fatalf("diff %q", got)
	}
}

func TestLessonCountsCharacters(t *testing.T) {
	c := Candidate{File: "tools.md", Content: "x", Reason: "r", Lesson: strings.Repeat("é", 150)}
	if why := check(c); why != "" {
		t.Fatalf("150-char lesson rejected: %s", why)
	}
	if s := reflectSystem(2); !strings.Contains(s, "200 characters") || !strings.Contains(s, "16 KiB") {
		t.Fatalf("prompt does not state the limits: %s", s)
	}
}

// A first turn that never logged its end, then a resume, must not borrow the next turn's stats.
func TestFirstTurnStopsAtResume(t *testing.T) {
	evs := []session.Event{startEv(), userEv("task one"), startEv(), userEv("task two"), endEv(baseStats)}
	if _, _, ok := FirstTurn(evs); ok {
		t.Fatal("task one paired with task two's turn")
	}
}

func TestReflectLoggedAndSubagentLogsKept(t *testing.T) {
	root := evolveRepo(t, nil)
	f := &fakeProbe{child: true, stats: map[string]TurnStats{"A": {
		Status: "done", Usage: model.Usage{Input: 1},
		Test: model.TestPass,
	}}}
	if err := Run(context.Background(), opts(root), deps(&scriptProvider{first: candidates(candA)}, f,
		&bytes.Buffer{})); err != nil {
		t.Fatal(err)
	}
	runs, _ := filepath.Glob(filepath.Join(root, ".clicoder", "evolve", "*"))
	var run string
	for _, r := range runs {
		if fi, err := os.Stat(r); err == nil && fi.IsDir() {
			run = r
		}
	}
	b, err := os.ReadFile(filepath.Join(run, "reflect.json"))
	if err != nil || !strings.Contains(string(b), "fix it") || !strings.Contains(string(b), `\"ra\"`) {
		t.Fatalf("reflect log %q, %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(run, "1-c1.jsonl")); err != nil {
		t.Fatalf("subagent log not kept: %v", err)
	}
}

func TestCleanupFailureWarns(t *testing.T) {
	root := evolveRepo(t, nil)
	logs, err := selectSessions(opts(root))
	if err != nil {
		t.Fatal(err)
	}
	base, err := replayable(context.Background(), root, logs)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	r := &probeRun{
		o: opts(root), d: deps(&scriptProvider{}, &fakeProbe{}, &out), base: base, runID: "r",
		remove: func(context.Context, string, string) error { return errors.New("locked") },
	}
	r.probeOne(context.Background(), 1, Candidate{File: "tools.md", Content: "A"}, &capProvider{left: 1})
	if !strings.Contains(out.String(), "warning") || !strings.Contains(out.String(), "locked") {
		t.Fatalf("output %q", out.String())
	}
	git(t, root, "worktree", "prune")
}
