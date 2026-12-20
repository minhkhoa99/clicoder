package harness

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAgentsMD(t *testing.T) {
	root := t.TempDir()
	without, err := Load("", root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("build: go build\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := Load("", root)
	if err != nil {
		t.Fatal(err)
	}
	if last := h.Static[len(h.Static)-1]; last != "# AGENTS.md\n\nbuild: go build" {
		t.Fatalf("last static section %q", last)
	}
	if h.Prefix(nil).StaticCount != without.Prefix(nil).StaticCount+1 {
		t.Fatal("AGENTS.md is a cached static section")
	}
	if h.Hash != without.Hash {
		t.Fatal("the harness hash names the harness files, not AGENTS.md")
	}
}

func TestLoadEmptyAgentsMD(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte(" \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, _ := Load("", root)
	without, _ := Load("", t.TempDir())
	if len(h.Static) != len(without.Static) {
		t.Fatal("an empty AGENTS.md adds nothing")
	}
}

func TestLoadUserNoAgentsMD(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "AGENTS.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, _ := LoadUser(home)
	for _, s := range h.Static {
		if s == "# AGENTS.md\n\nx" {
			t.Fatal("LoadUser reads no project file")
		}
	}
}
