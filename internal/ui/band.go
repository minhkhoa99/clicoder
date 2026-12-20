package ui

import (
	"clicoder/internal/model"
	"fmt"
	"strconv"
)

// Band renders: $0.012 · in 12.3k (cache 89%) · out 420 · 3 tool · test ✓ · harness a1b2c3
func Band(b BandData) string {
	in := b.Usage.Input + b.Usage.CacheRead + b.Usage.CacheWrite
	s := fmt.Sprintf("$%.3f · in %s (cache %d%%) · out %s · %d tool",
		b.Cost, short(in), int(b.CacheRatio*100+0.5), short(b.Usage.Output), b.Tools)
	switch b.Test {
	case model.TestPass:
		s += " · test ✓"
	case model.TestFail:
		s += " · test ✗"
	}
	s += " · harness " + b.Harness[:min(6, len(b.Harness))]
	if b.Warn != "" {
		s += " · ⚠ " + b.Warn
	}
	return s
}

func short(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return strconv.Itoa(n)
}
