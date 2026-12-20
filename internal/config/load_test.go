package config

import (
	"os"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestConfigDefaults(t *testing.T) {
	c, err := Load(nil, env(nil))
	if err != nil {
		t.Fatal(err)
	}
	wd, _ := os.Getwd()
	// Empty model and effort mean "from harness.json".
	if c.Model != "" || c.Effort != "" || c.Root != wd || c.Yes || c.Quiet {
		t.Fatalf("defaults %+v", c)
	}
}

func TestConfigFlags(t *testing.T) {
	c, err := Load([]string{"--effort", "low", "--yes", "--quiet", "--resume", "abc", "--root", "D:/x"}, env(nil))
	if err != nil || c.Effort != "low" || !c.Yes || !c.Quiet || c.Resume != "abc" || c.Root != "D:/x" {
		t.Fatalf("c=%+v err=%v", c, err)
	}
}

func TestConfigBadEffort(t *testing.T) {
	if _, err := Load([]string{"--effort", "huge"}, env(nil)); err == nil {
		t.Fatal("want error for bad effort")
	}
}

func TestConfigEnvModel(t *testing.T) {
	c, err := Load(nil, env(map[string]string{"CLICODER_MODEL": "claude-sonnet-5-5"}))
	if err != nil || c.Model != "claude-sonnet-5-5" {
		t.Fatalf("c=%+v err=%v", c, err)
	}
	c, _ = Load([]string{"--model", "claude-haiku-5-5"}, env(map[string]string{"CLICODER_MODEL": "x"}))
	if c.Model != "claude-haiku-5-5" {
		t.Fatalf("flag must beat env, got %q", c.Model)
	}
}

func TestTrustHooksFlag(t *testing.T) {
	c, err := Load([]string{"--trust-hooks"}, func(string) string { return "" })
	if err != nil || !c.TrustHooks {
		t.Fatalf("TrustHooks %v, err %v", c.TrustHooks, err)
	}
}

func TestLoadTUIFlag(t *testing.T) {
	c, err := Load([]string{"--tui"}, func(string) string { return "" })
	if err != nil || !c.TUI {
		t.Fatal(c.TUI, err)
	}
}

func TestLoadREPLFlag(t *testing.T) {
	c, err := Load([]string{"--repl"}, func(string) string { return "" })
	if err != nil || !c.REPL || c.TUI {
		t.Fatal(c.REPL, c.TUI, err)
	}
}
