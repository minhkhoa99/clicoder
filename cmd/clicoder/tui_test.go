package main

import (
	"clicoder/internal/config"
	"path/filepath"
	"testing"
)

func TestTUIOptions(t *testing.T) {
	o, err := tuiOptions(config.Config{Root: t.TempDir()}, nil)
	if err != nil || o.Model != "claude-opus-5-5" || o.Provider != "Anthropic" || o.Version != "dev" {
		t.Fatal(o, err)
	}
	o, _ = tuiOptions(config.Config{Root: t.TempDir(), Model: "deepseek/deepseek-chat"}, nil)
	if o.Model != "deepseek/deepseek-chat" || o.Provider != "DeepSeek" {
		t.Fatal(o)
	}
}

func TestTUIOptionsAbsoluteCwd(t *testing.T) {
	o, err := tuiOptions(config.Config{Root: "."}, nil)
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

func TestWantTUI(t *testing.T) {
	for _, c := range []struct {
		sc     subCmd
		cfg    config.Config
		isTerm bool
		want   bool
	}{
		{subCmd{}, config.Config{}, true, true},                       // plain `clicoder` in a terminal
		{subCmd{}, config.Config{}, false, false},                     // piped: the line REPL
		{subCmd{}, config.Config{REPL: true}, true, false},            // --repl
		{subCmd{Name: "resume"}, config.Config{}, true, false},        // not in the UI yet
		{subCmd{}, config.Config{Resume: "x"}, true, false},           // ditto
		{subCmd{}, config.Config{TrustHooks: true}, true, false},      // ditto
		{subCmd{}, config.Config{TUI: true}, false, true},             // --tui insists, and reports the error
		{subCmd{}, config.Config{TUI: true, Resume: "x"}, true, true}, // --tui reports the conflict
	} {
		if got := wantTUI(c.sc, c.cfg, c.isTerm); got != c.want {
			t.Errorf("%+v %+v term=%v: %v", c.sc, c.cfg, c.isTerm, got)
		}
	}
}

func TestTUIOptionsMouse(t *testing.T) {
	if o, _ := tuiOptions(config.Config{Root: t.TempDir()}, nil); !o.Mouse {
		t.Fatal("mouse is on by default")
	}
	off := false
	if o, _ := tuiOptions(config.Config{Root: t.TempDir(), File: config.File{Mouse: &off}}, nil); o.Mouse {
		t.Fatal(`"mouse": false turns it off`)
	}
}
