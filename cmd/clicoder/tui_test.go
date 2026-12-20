package main

import (
	"clicoder/internal/config"
	"path/filepath"
	"testing"
)

func TestTUIOptions(t *testing.T) {
	o, err := tuiOptions(config.Config{Root: t.TempDir()})
	if err != nil || o.Model != "claude-opus-5-5" || o.Provider != "Anthropic" || o.Version != "dev" {
		t.Fatal(o, err)
	}
	o, _ = tuiOptions(config.Config{Root: t.TempDir(), Model: "deepseek/deepseek-chat"})
	if o.Model != "deepseek/deepseek-chat" || o.Provider != "DeepSeek" {
		t.Fatal(o)
	}
}

func TestTUIOptionsAbsoluteCwd(t *testing.T) {
	o, err := tuiOptions(config.Config{Root: "."})
	if err != nil || !filepath.IsAbs(o.Cwd) {
		t.Fatal(o.Cwd, err)
	}
}

func TestTUIConflict(t *testing.T) {
	if tuiConflict(subCmd{}, config.Config{}) != "" {
		t.Fatal("plain --tui rejected")
	}
	for _, c := range []struct {
		sc  subCmd
		cfg config.Config
	}{
		{subCmd{Name: "resume"}, config.Config{}},
		{subCmd{}, config.Config{Resume: "x"}},
		{subCmd{}, config.Config{TrustHooks: true}},
	} {
		if tuiConflict(c.sc, c.cfg) == "" {
			t.Errorf("%+v %+v accepted", c.sc, c.cfg)
		}
	}
}
