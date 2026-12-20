package harness

import (
	"clicoder/internal/model"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestProfilesLayered(t *testing.T) {
	h := assemble(t, nil, nil)
	ex, ok := h.Profiles["explore"]
	if !ok || !slices.Contains(ex.Tools, "read") || ex.Effort != "low" || ex.MaxSteps != 30 || ex.Prompt == "" {
		t.Fatalf("embedded explore = %+v", ex)
	}
	h = assemble(t, nil, fstest.MapFS{"profiles/explore.json": file(`{"tools":["read"],"maxSteps":5}`)})
	if ex = h.Profiles["explore"]; !slices.Equal(ex.Tools, []string{"read"}) || ex.Effort != "low" || ex.MaxSteps != 5 {
		t.Fatalf("overridden explore = %+v", ex)
	}
}

func TestProfileValidation(t *testing.T) {
	for name, body := range map[string]string{
		"effort":     `{"effort":"fast"}`,
		"taskBudget": `{"taskBudget":100}`,
		"maxSteps":   `{"maxSteps":-1}`,
		"bad json":   `{"tools":`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Assemble(layers(nil, fstest.MapFS{"profiles/p.json": file(body)}))
			if !errors.Is(err, ErrBadProfile) || !strings.Contains(err.Error(), "project profiles/p.json") {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestProfileBadNameSkipped(t *testing.T) {
	h := assemble(t, nil, fstest.MapFS{"profiles/Bad_Name.json": file(`{}`)})
	if _, ok := h.Profiles["Bad_Name"]; ok || len(h.Warnings) != 1 || !strings.Contains(h.Warnings[0], "Bad_Name.json") {
		t.Fatalf("profiles %v, warnings %q", h.Profiles, h.Warnings)
	}
}

func TestProfilePrefix(t *testing.T) {
	h := assemble(t, nil, nil)
	tools := []model.ToolSpec{{Name: "read"}}
	base, got := h.Prefix(tools), h.ProfilePrefix(Profile{Prompt: "P"}, tools)
	if !slices.Equal(got.System, append(slices.Clone(base.System), "P")) || got.StaticCount != base.StaticCount {
		t.Fatalf("profile prefix %q", got.System)
	}
	if empty := h.ProfilePrefix(Profile{}, tools); !slices.Equal(empty.System, base.System) {
		t.Fatalf("empty prompt added a section: %q", empty.System)
	}
}

func TestHashCoversProfiles(t *testing.T) {
	a := assemble(t, nil, fstest.MapFS{"profiles/p.json": file(`{"tools":["read"],"prompt":"one"}`)})
	b := assemble(t, nil, fstest.MapFS{"profiles/p.json": file(`{"tools":["read"],"prompt":"two"}`)})
	if a.Hash == b.Hash {
		t.Fatal("profile change kept the hash")
	}
}

func TestDefaultTestPatterns(t *testing.T) {
	h := assemble(t, nil, nil)
	if !slices.Contains(h.Settings.Test, "go test*") || slices.Contains(h.Settings.Test, "go vet*") ||
		!slices.Contains(h.Settings.Tools, "task") {
		t.Fatalf("test %v, tools %v", h.Settings.Test, h.Settings.Tools)
	}
	h = assemble(t, nil, fstest.MapFS{"harness.json": file(`{"test":["make check*"]}`)})
	if !slices.Equal(h.Settings.Test, []string{"make check*"}) {
		t.Fatalf("project test = %v", h.Settings.Test)
	}
}

func TestProfileStepCap(t *testing.T) {
	_, err := Assemble(layers(nil, fstest.MapFS{"profiles/p.json": file(`{"tools":["read"],"maxSteps":51}`)}))
	if !errors.Is(err, ErrBadProfile) {
		t.Fatalf("err = %v", err)
	}
}

func TestProfileWithoutEnabledToolsDropped(t *testing.T) {
	h := assemble(t, nil, fstest.MapFS{
		"profiles/sh.json": file(`{"tools":["shell"]}`),
		"harness.json":     file(`{"tools":["read","grep","task"]}`),
	})
	if _, ok := h.Profiles["sh"]; ok || len(h.Warnings) != 1 || !strings.Contains(h.Warnings[0], "sh") {
		t.Fatalf("profiles %v, warnings %q", h.Profiles, h.Warnings)
	}
	if _, ok := h.Profiles["explore"]; !ok {
		t.Fatal("explore dropped")
	}
}
