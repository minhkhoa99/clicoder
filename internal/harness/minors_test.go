package harness

import (
	"clicoder/internal/model"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestProjectToolsOnlyNarrow(t *testing.T) {
	global := fstest.MapFS{"harness.json": file(`{"tools":["read","grep"]}`)}
	h := assemble(t, global, fstest.MapFS{"harness.json": file(`{"tools":["read","shell"]}`)})
	if !slices.Equal(h.Settings.Tools, []string{"read"}) {
		t.Fatalf("tools = %v, want [read]", h.Settings.Tools)
	}
	if len(h.Warnings) != 1 || !strings.Contains(h.Warnings[0], "shell") {
		t.Fatalf("warnings = %q", h.Warnings)
	}
}

func TestEmptySkillSkipped(t *testing.T) {
	h := assemble(t, nil, fstest.MapFS{"skills/e.md": file(" \n"), "skills/a.md": file("A")})
	if _, ok := h.Skills["e"]; ok || len(h.Warnings) != 1 || !strings.Contains(h.Warnings[0], "e.md") {
		t.Fatalf("skills %q, warnings %q", h.Skills, h.Warnings)
	}
}

func TestHomeAsRootLoadsOnce(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".clicoder", "harness")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "harness.json"), []byte(`{"allow":["go test *"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := Load(home, home)
	if err != nil || len(h.Warnings) != 0 || !slices.Contains(h.Settings.Allow, "go test *") {
		t.Fatalf("allow %v, warnings %q, err %v", h.Settings.Allow, h.Warnings, err)
	}
}

func TestSkillsIndexNeedsSkillTool(t *testing.T) {
	h := assemble(t, nil, fstest.MapFS{"skills/a.md": file("A"), "lessons.md": file("l1")})
	if p := h.Prefix(nil); len(p.System) != 4 || strings.Contains(strings.Join(p.System, "\n"), "Skills (") {
		t.Fatalf("index without skill tool: %q", p.System)
	}
	if p := h.Prefix([]model.ToolSpec{{Name: "skill"}}); len(p.System) != 5 {
		t.Fatalf("index missing with skill tool: %q", p.System)
	}
}
