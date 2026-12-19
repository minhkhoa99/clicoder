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
	if c.Model != "claude-opus-5-5" || c.Effort != "medium" || c.Root != wd || c.Yes || c.Quiet {
		t.Fatalf("defaults %+v", c)
	}
	if len(c.Allow) == 0 || len(c.Deny) == 0 {
		t.Fatal("missing default allow/deny lists")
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
