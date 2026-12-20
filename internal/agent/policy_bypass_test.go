package agent

import (
	"clicoder/internal/harness"
	"testing"
)

// Each command smuggles extra code past an allow pattern; all must ask.
func TestAllowBypassAsks(t *testing.T) {
	cfg := Config{Allow: []string{"go test *", "go build *", "go vet *", "git status*", "git diff*", "git log*"}}
	for _, cmd := range []string{
		"git status (New-Item -ItemType File -Path PWN)",
		"git status @(New-Item x)",
		"git status\rNew-Item x",
		"git status $env:X",
		"git status {calc}",
		`git status "x"`,
		"go test -exec calc .",
		"go test --exec=calc .",
		"go build -toolexec calc",
		"go vet -vettool=x ./...",
		"git log --output=C:/x",
		"git log --outp=C:/x",
		"git diff --ext-diff",
		"git log -c core.pager=calc",
		"git diff -C ../x",
	} {
		if got := Decide(cfg, "shell", shellInput(cmd)); got != DecideAsk {
			t.Errorf("%q: got %v, want DecideAsk", cmd, got)
		}
	}
	for _, cmd := range []string{"git status", "git diff --stat", "git log --oneline -n 5", "go test ./..."} {
		if got := Decide(cfg, "shell", shellInput(cmd)); got != DecideRun {
			t.Errorf("%q: got %v, want DecideRun", cmd, got)
		}
	}
}

// --yes promises the deny list still applies; usual spellings must be blocked.
func TestDenyBypassBlocked(t *testing.T) {
	cfg := Config{Deny: defaultHarness(t).Settings.Deny, Yes: true}
	for _, cmd := range []string{
		"Remove-Item -Recurse -Force C:/x",
		"rm -r -fo x",
		"ri -r x",
		"rd /s /q x",
		"del /s x",
		"git -C . push origin main",
		"git  push",
		"(git push)",
		"git status\rgit push",
		"git reset  --hard",
		"git clean -fdx",
		"Format-Volume -DriveLetter D",
	} {
		if got := Decide(cfg, "shell", shellInput(cmd)); got != DecideDeny {
			t.Errorf("%q: got %v, want DecideDeny", cmd, got)
		}
	}
	if got := Decide(cfg, "shell", shellInput("make build")); got != DecideRun {
		t.Errorf("make build with --yes: got %v, want DecideRun", got)
	}
}

func TestDefaultAllowIsReadOnly(t *testing.T) {
	h := defaultHarness(t)
	cfg := Config{Allow: h.Settings.Allow, Deny: h.Settings.Deny}
	if got := Decide(cfg, "shell", shellInput("go test ./...")); got != DecideAsk {
		t.Errorf("go test runs repo code the agent can edit freely; got %v, want DecideAsk", got)
	}
}

// defaultHarness is the embedded harness alone: no global or project layer.
func defaultHarness(t *testing.T) harness.Harness {
	t.Helper()
	h, err := harness.Load("", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return h
}
