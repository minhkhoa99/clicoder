package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEffective(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".clicoder", "harness")
	if err := os.MkdirAll(filepath.Join(dir, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"tools.md": "project tools", "skills/x.md": "# x\nbody"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files, err := Effective("", root)
	if err != nil {
		t.Fatal(err)
	}
	if files["tools.md"] != "project tools" || !strings.Contains(files["skills/x.md"], "body") {
		t.Fatalf("files %q", files)
	}
	if g := files["guardrails.md"]; g == "" || g == "project tools" {
		t.Fatalf("guardrails %q", g)
	}
	if _, ok := files["system.md"]; !ok {
		t.Fatal("system.md missing")
	}
}

func TestLoadUserSkipsProject(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".clicoder", "harness")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "harness.json"), []byte(`{"test":["evil*"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root) // a relative project path must not sneak back in
	h, err := LoadUser(filepath.Join(root, "home"))
	if err != nil || strings.Contains(strings.Join(h.Settings.Test, " "), "evil") || len(h.Settings.Test) == 0 {
		t.Fatalf("test %q, err %v", h.Settings.Test, err)
	}
}
