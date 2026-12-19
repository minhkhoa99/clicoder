package harness

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"strings"
)

//go:embed default/*.md
var defaults embed.FS

var order = []string{"system.md", "guardrails.md", "tools.md"}

// Load returns the embedded default harness. Layered overrides arrive in Plan 2.
func Load() Harness {
	h := Harness{Sections: make([]string, 0, len(order))}
	for _, name := range order {
		b, err := defaults.ReadFile("default/" + name)
		if err != nil {
			continue // cannot happen for embedded files; TestDefaultSectionsOrder guards it
		}
		h.Sections = append(h.Sections, strings.TrimSpace(string(b)))
	}
	sum := sha256.Sum256([]byte(strings.Join(h.Sections, "\x00")))
	h.Hash = hex.EncodeToString(sum[:])
	return h
}
