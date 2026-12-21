package agent

import (
	"clicoder/internal/model"
	"slices"
	"testing"
)

// Plan mode always asks for shell: a grant is an allow pattern and must not skip that.
func TestPlanModeIgnoresGrants(t *testing.T) {
	ap := &scriptApprover{answers: []model.Approval{always}}
	runScript(t, ap, func(c *Config) { c.Mode = model.PermPlan },
		uses("shell", shellInput("npm install x")), uses("shell", shellInput("npm install y")))
	if len(ap.asked) != 2 {
		t.Fatal(ap.asked)
	}
}

func TestShellPatternRefusesBroadGrants(t *testing.T) {
	for _, cmd := range []string{
		"python -m pytest", "powershell -NoProfile Get-Date", "cmd /c dir", "node x.js", "bash x.sh",
		"git submodule status", "git bisect start", "git rebase main", "C:\\Python\\python.exe x.py",
		"npm +x", "git push --receive-pack=./x.bat .",
	} {
		if p := ShellPattern(cmd); p != "" {
			t.Errorf("%q: %q", cmd, p)
		}
	}
	if p := ShellPattern("npm test -- -x"); p != "npm test *" {
		t.Fatal(p)
	}
}

// "npm test" granted covers "npm test" and "npm test x", not "npm test-x".
func TestGrantMatchesWords(t *testing.T) {
	ap := &scriptApprover{answers: []model.Approval{always}}
	runScript(t, ap, nil, uses("shell", shellInput("npm test")), uses("shell", shellInput("npm test")),
		uses("shell", shellInput("npm test ./a")), uses("shell", shellInput("npm test-x")))
	if want := []string{"shell npm test", "shell npm test-x"}; !slices.Equal(ap.asked, want) {
		t.Fatal(ap.asked)
	}
}

func TestGlobRunsInParallel(t *testing.T) {
	if !readOnlyTools["glob"] {
		t.Fatal("glob only reads")
	}
}
