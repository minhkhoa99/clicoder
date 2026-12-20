package main

import (
	"clicoder/internal/config"
	"clicoder/internal/model"
	"os"
	"slices"
	"testing"
)

// TestMain points the home at an empty dir, so config.Load never reads the user's own config.json.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "clicoder-home")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("HOME", dir)
	_ = os.Setenv("USERPROFILE", dir)
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func ollamaFile() config.File {
	return config.File{
		Providers: map[string]config.Provider{"ollama": {BaseURL: "http://localhost:11434/v1", Models: []string{"q"}}},
		Recent:    []string{"ollama/q"},
	}
}

func TestNewRouterUsesConfig(t *testing.T) {
	r := newRouter(ollamaFile())
	if r.Extra["ollama"].URL != "http://localhost:11434/v1" || !slices.Equal(r.Extra["ollama"].Models, []string{"q"}) {
		t.Fatalf("%+v", r.Extra)
	}
}

func TestTUIOptionsModels(t *testing.T) {
	cfg := config.Config{Root: t.TempDir(), File: ollamaFile()}
	o, err := tuiOptions(cfg, newRouter(cfg.File).Extra)
	if err != nil || !slices.Equal(o.Recent, []string{"ollama/q"}) {
		t.Fatal(o.Recent, err)
	}
	if !slices.Contains(o.Models, model.ModelChoice{ID: "ollama/q", Provider: "ollama"}) {
		t.Fatalf("%+v", o.Models)
	}
}
