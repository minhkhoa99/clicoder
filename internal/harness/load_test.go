package harness

import (
	"strings"
	"testing"
)

func TestHarnessHashStable(t *testing.T) {
	a, b := Load(), Load()
	if a.Hash != b.Hash || len(a.Hash) < 12 {
		t.Fatalf("hash %q vs %q", a.Hash, b.Hash)
	}
}

func TestDefaultSectionsOrder(t *testing.T) {
	h := Load()
	if len(h.Sections) != 3 {
		t.Fatalf("%d sections, want 3", len(h.Sections))
	}
	for i, want := range []string{"Skipped/Risks:", "outside the project", "grep"} {
		if !strings.Contains(h.Sections[i], want) {
			t.Errorf("section %d missing %q", i, want)
		}
	}
}
