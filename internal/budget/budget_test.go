package budget

import (
	"clicoder/internal/model"
	"fmt"
	"math"
	"strings"
	"testing"
	"unicode/utf8"
)

const markerPrefix = "[cắt "

func TestTruncateShortUnchanged(t *testing.T) {
	in := strings.Repeat("x\n", 10)
	out, cut := Truncate(in, DefaultLimits)
	if out != in || cut {
		t.Fatalf("cut=%v out changed", cut)
	}
}

func TestTruncateLines(t *testing.T) {
	var b strings.Builder
	for i := range 1000 {
		fmt.Fprintf(&b, "line-%d\n", i)
	}
	out, cut := Truncate(b.String(), DefaultLimits)
	if !cut {
		t.Fatal("cut=false")
	}
	for _, want := range []string{"line-0\n", "line-999", "[cắt 800 dòng; dùng grep hoặc read với dải dòng]"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(out, "line-500\n") {
		t.Error("middle line kept")
	}
}

func TestTruncateSingleHugeLine(t *testing.T) {
	out, cut := Truncate(strings.Repeat("a", 1<<20), DefaultLimits)
	if !cut || len(out) > 16<<10+100 || !strings.Contains(out, markerPrefix) {
		t.Fatalf("cut=%v len=%d", cut, len(out))
	}
}

func TestTruncateManyLongLinesByBytes(t *testing.T) {
	in := strings.Repeat(strings.Repeat("b", 1000)+"\n", 150) // under line limit, over byte limit
	out, cut := Truncate(in, DefaultLimits)
	if !cut || len(out) > 16<<10+100 {
		t.Fatalf("cut=%v len=%d", cut, len(out))
	}
}

func TestTruncateInvalidUTF8(t *testing.T) {
	out, _ := Truncate(strings.Repeat("\xff\xfe", 40000), DefaultLimits)
	if !utf8.ValidString(out) {
		t.Fatal("output not valid UTF-8")
	}
	short, _ := Truncate("ok\xff", DefaultLimits)
	if !utf8.ValidString(short) {
		t.Fatal("short output not valid UTF-8")
	}
}

func TestWindow(t *testing.T) {
	for _, tt := range []struct {
		model    string
		override int
		want     int
	}{
		{"claude-opus-5-5", 5, 5},
		{"claude-opus-5-5", 0, 1_000_000},
		{"claude-haiku-5-5", 0, 1_000_000},
		{"x", 0, 200_000},
	} {
		if got := Window(tt.model, tt.override); got != tt.want {
			t.Errorf("Window(%q, %d) = %d, want %d", tt.model, tt.override, got, tt.want)
		}
	}
}

func TestShouldCompact(t *testing.T) {
	if ShouldCompact(700_000, 1_000_000) || !ShouldCompact(700_001, 1_000_000) || ShouldCompact(0, 0) {
		t.Fatal("threshold is not 70% of the window")
	}
}

func TestCost(t *testing.T) {
	u := model.Usage{Input: 1e6, Output: 1e6, CacheRead: 1e6, CacheWrite: 1e6}
	if got := Cost(u, Prices["claude-opus-5-5"]); math.Abs(got-29.20) > 1e-9 {
		t.Fatalf("cost = %v, want 29.20", got)
	}
}

func TestAdd(t *testing.T) {
	a := model.Usage{Input: 1, Output: 2, CacheRead: 3, CacheWrite: 4}
	got := Add(a, model.Usage{Input: 10, Output: 20, CacheRead: 30, CacheWrite: 40})
	if got != (model.Usage{Input: 11, Output: 22, CacheRead: 33, CacheWrite: 44}) {
		t.Fatalf("got %+v", got)
	}
}

func TestCacheRatio(t *testing.T) {
	if got := CacheRatio(model.Usage{Input: 100, CacheRead: 900}); math.Abs(got-0.9) > 1e-9 {
		t.Fatalf("ratio = %v", got)
	}
	if got := CacheRatio(model.Usage{}); got != 0 {
		t.Fatalf("zero usage ratio = %v", got)
	}
}
