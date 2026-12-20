package evolve

import (
	"clicoder/internal/model"
	"fmt"
	"strings"
)

// Better reports whether candidate stats c beat the baseline: the turn finished, tests are
// no worse, and it used fewer weighted tokens (or as many in fewer steps). Pure.
func Better(base, c TurnStats) (bool, string) {
	if c.Status != "done" {
		return false, "did not finish: " + c.Status
	}
	if worse(base.Test, c.Test) {
		return false, "tests worse: " + testName(base.Test) + " → " + testName(c.Test)
	}
	bw, cw := Weighted(base.Usage), Weighted(c.Usage)
	if cw < bw || cw == bw && c.Steps < base.Steps {
		return true, ""
	}
	return false, "not cheaper"
}

func worse(base, c model.TestStatus) bool {
	switch base {
	case model.TestPass:
		return c != model.TestPass
	case model.TestNone:
		return c == model.TestFail
	}
	return false
}

// Pick returns the index of the best outcome that beats the baseline, or -1. Pure.
func Pick(base TurnStats, outs []Outcome) int {
	best := -1
	for i, o := range outs {
		if ok, _ := Better(base, o.Stats); o.Err != nil || !ok {
			continue
		}
		if best < 0 || cheaper(o.Stats, outs[best].Stats) {
			best = i
		}
	}
	return best
}

func cheaper(a, b TurnStats) bool {
	aw, bw := Weighted(a.Usage), Weighted(b.Usage)
	return aw < bw || aw == bw && a.Steps < b.Steps
}

// Table renders the baseline and each outcome; the winner's row ends with ✓. Pure.
func Table(base TurnStats, outs []Outcome) string {
	var sb strings.Builder
	row := func(name string, st TurnStats, end string) {
		fmt.Fprintf(&sb, "%-22s %-8s %9d %5d  %-4s  %s\n", name, clip(st.Status, 8), Weighted(st.Usage), st.Steps,
			testName(st.Test), end)
	}
	fmt.Fprintf(&sb, "%-22s %-8s %9s %5s  %-4s  %s\n", "candidate", "status", "tokens", "steps", "test", "result")
	row("baseline", base, "")
	win := Pick(base, outs)
	for i, o := range outs {
		name := fmt.Sprintf("%d %s", i+1, o.Candidate.File)
		switch _, why := Better(base, o.Stats); {
		case o.Err != nil:
			fmt.Fprintf(&sb, "%-22s error: %s\n", name, o.Err)
		case i == win:
			row(name, o.Stats, "✓")
		default:
			row(name, o.Stats, why)
		}
	}
	return sb.String()
}

func testName(t model.TestStatus) string {
	switch t {
	case model.TestPass:
		return "pass"
	case model.TestFail:
		return "fail"
	}
	return "-"
}
