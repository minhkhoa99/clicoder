package main

import (
	"clicoder/internal/config"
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
