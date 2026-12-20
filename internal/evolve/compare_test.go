package evolve

import (
	"clicoder/internal/model"
	"errors"
	"strings"
	"testing"
)

func stats(status string, tokens, steps int, test model.TestStatus) TurnStats {
	return TurnStats{Status: status, Usage: model.Usage{Input: tokens}, Steps: steps, Test: test}
}

func TestBetter(t *testing.T) {
	tests := []struct {
		name    string
		base, c TurnStats
		ok      bool
		why     string
	}{
		{"tests worse", stats("done", 100, 5, model.TestPass), stats("done", 50, 2, model.TestFail), false, "tests worse"},
		{"none cheaper", stats("done", 100, 5, model.TestNone), stats("done", 50, 5, model.TestNone), true, ""},
		{"none to fail", stats("done", 100, 5, model.TestNone), stats("done", 50, 5, model.TestFail), false, "tests worse"},
		{"fail cheaper", stats("done", 100, 5, model.TestFail), stats("done", 50, 5, model.TestFail), true, ""},
		{
			"error", stats("done", 100, 5, model.TestNone), stats("error: x", 10, 1, model.TestNone), false,
			"did not finish",
		},
		{"fewer steps", stats("done", 100, 5, model.TestNone), stats("done", 100, 4, model.TestNone), true, ""},
		{"same", stats("done", 100, 5, model.TestNone), stats("done", 100, 5, model.TestNone), false, "not cheaper"},
		{"dearer", stats("done", 100, 5, model.TestNone), stats("done", 101, 1, model.TestNone), false, "not cheaper"},
	}
	for _, tt := range tests {
		ok, why := Better(tt.base, tt.c)
		if ok != tt.ok || !strings.Contains(why, tt.why) {
			t.Errorf("%s: ok %v why %q", tt.name, ok, why)
		}
	}
}

func TestPick(t *testing.T) {
	base := stats("done", 100, 5, model.TestPass)
	outs := []Outcome{
		{Stats: stats("done", 10, 1, model.TestPass), Err: errors.New("worktree")},
		{Stats: stats("done", 50, 3, model.TestFail)},
		{Stats: stats("done", 80, 3, model.TestPass)},
		{Stats: stats("done", 60, 4, model.TestPass)},
	}
	if got := Pick(base, outs); got != 3 {
		t.Fatalf("pick %d", got)
	}
	if got := Pick(base, outs[:2]); got != -1 {
		t.Fatalf("pick with no winner %d", got)
	}
}

func TestTable(t *testing.T) {
	base := stats("done", 100, 5, model.TestPass)
	outs := []Outcome{
		{Candidate: Candidate{File: "tools.md"}, Stats: stats("done", 60, 4, model.TestPass)},
		{Candidate: Candidate{File: "system.md"}, Err: errors.New("boom")},
	}
	lines := strings.Split(strings.TrimRight(Table(base, outs), "\n"), "\n")
	if len(lines) != 4 || !strings.Contains(lines[1], "baseline") || !strings.HasSuffix(lines[2], "✓") ||
		!strings.Contains(lines[3], "boom") {
		t.Fatalf("table:\n%s", strings.Join(lines, "\n"))
	}
}
