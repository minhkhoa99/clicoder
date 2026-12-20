package harness

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

func file(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

func layers(global, project fstest.MapFS) []Layer {
	return []Layer{
		{Name: "embedded", FS: embedded()},
		{Name: "global", FS: global},
		{Name: "project", FS: project, Project: true},
	}
}

func assemble(t *testing.T, global, project fstest.MapFS) Harness {
	t.Helper()
	h, err := Assemble(layers(global, project))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestDefaultSectionsOrder(t *testing.T) {
	h := assemble(t, nil, nil)
	if len(h.Static) != 3 {
		t.Fatalf("%d static sections, want 3", len(h.Static))
	}
	for i, want := range []string{"Skipped/Risks:", "outside the project", "grep"} {
		if !strings.Contains(h.Static[i], want) {
			t.Errorf("section %d missing %q", i, want)
		}
	}
	if h.Settings.Model != "claude-opus-5-5" || h.Settings.Effort != "medium" {
		t.Errorf("settings = %+v", h.Settings)
	}
}

func TestHarnessHashStable(t *testing.T) {
	a, b := assemble(t, nil, nil), assemble(t, nil, nil)
	if a.Hash != b.Hash || len(a.Hash) != 64 {
		t.Fatalf("hash %q vs %q", a.Hash, b.Hash)
	}
}

func TestLayerOverridesPerFile(t *testing.T) {
	h := assemble(t, nil, fstest.MapFS{"system.md": file("PROJECT RULES")})
	if h.Static[0] != "PROJECT RULES" || !strings.Contains(h.Static[1], "outside the project") {
		t.Fatalf("static = %q", h.Static)
	}
}

func TestSettingsMergePerKey(t *testing.T) {
	h := assemble(t, fstest.MapFS{"harness.json": file(`{"effort":"low"}`)}, nil)
	if h.Settings.Effort != "low" || h.Settings.Model != "claude-opus-5-5" {
		t.Fatalf("settings = %+v", h.Settings)
	}
}

func TestProjectAllowIgnored(t *testing.T) {
	base := assemble(t, nil, nil).Settings
	h := assemble(t, nil, fstest.MapFS{"harness.json": file(`{"allow":["*"],"deny":["curl*"]}`)})
	if !slices.Equal(h.Settings.Allow, base.Allow) {
		t.Fatalf("allow = %v, want %v", h.Settings.Allow, base.Allow)
	}
	for _, d := range append(base.Deny, "curl*") {
		if !slices.Contains(h.Settings.Deny, d) {
			t.Errorf("deny missing %q", d)
		}
	}
	if len(h.Warnings) == 0 || !strings.Contains(h.Warnings[0], "project harness.json: allow ignored") {
		t.Fatalf("warnings = %q", h.Warnings)
	}
}

func TestBadSettings(t *testing.T) {
	for _, js := range []string{`{`, `{"effort":"fast"}`, `{"taskBudget":5000}`} {
		_, err := Assemble(layers(fstest.MapFS{"harness.json": file(js)}, nil))
		if !errors.Is(err, ErrBadSettings) || !strings.Contains(err.Error(), "global") {
			t.Errorf("%s: err = %v", js, err)
		}
	}
}

func TestLessonsCapped(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 75; i++ {
		b.WriteString("lesson " + strconv.Itoa(i) + "\n")
	}
	h := assemble(t, nil, fstest.MapFS{"lessons.md": file(b.String())})
	if len(h.Dynamic) != 1 {
		t.Fatalf("dynamic = %q", h.Dynamic)
	}
	d := h.Dynamic[0]
	if !strings.HasPrefix(d, "Lessons from earlier sessions:\n") || strings.Contains(d, "lesson 15\n") ||
		!strings.Contains(d, "lesson 16\n") || !strings.HasSuffix(d, "lesson 75") {
		t.Fatalf("lessons = %q", d)
	}
}

func TestSkillsIndex(t *testing.T) {
	h := assemble(t, nil, fstest.MapFS{
		"skills/b.md":        file("# Build\nbody"),
		"skills/a.md":        file("\nAudit things\n"),
		"skills/Bad Name.md": file("x"),
	})
	want := "Skills (load one with the skill tool):\n- a: Audit things\n- b: Build"
	if len(h.Dynamic) != 1 || h.Dynamic[0] != want {
		t.Fatalf("dynamic = %q", h.Dynamic)
	}
	if h.Skills["b"] != "# Build\nbody" || len(h.Skills) != 2 {
		t.Fatalf("skills = %q", h.Skills)
	}
	if len(h.Warnings) != 1 || !strings.Contains(h.Warnings[0], "Bad Name") {
		t.Fatalf("warnings = %q", h.Warnings)
	}
}

func TestNoDynamicWhenEmpty(t *testing.T) {
	if h := assemble(t, nil, nil); len(h.Dynamic) != 0 {
		t.Fatalf("dynamic = %q", h.Dynamic)
	}
}

func TestHashChangesWithSkillBody(t *testing.T) {
	a := assemble(t, nil, fstest.MapFS{"skills/a.md": file("A\none")})
	b := assemble(t, nil, fstest.MapFS{"skills/a.md": file("A\ntwo")})
	if a.Hash == b.Hash {
		t.Fatal("hash ignores skill body")
	}
}

func TestPrefix(t *testing.T) {
	h := assemble(t, nil, fstest.MapFS{"lessons.md": file("l1")})
	p := h.Prefix(nil)
	if p.StaticCount != 3 || len(p.System) != 4 {
		t.Fatalf("prefix = %+v", p)
	}
}

func TestLoadMissingDirs(t *testing.T) {
	h, err := Load(t.TempDir(), t.TempDir())
	if err != nil || len(h.Static) != 3 {
		t.Fatalf("Load = %+v, %v", h, err)
	}
}
