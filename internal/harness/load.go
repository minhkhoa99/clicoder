package harness

import (
	"clicoder/internal/model"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

//go:embed default
var defaults embed.FS

// order is the fixed order of static sections: the cache contract (spec §8).
var order = []string{"system.md", "guardrails.md", "tools.md"}

// Load assembles the embedded defaults, ~/.clicoder/harness and <root>/.clicoder/harness.
// A missing directory is skipped; an empty home skips the global layer.
func Load(home, root string) (Harness, error) {
	ls := []Layer{{Name: "embedded", FS: embedded()}}
	if home != "" {
		ls = append(ls, Layer{Name: "global", FS: os.DirFS(filepath.Join(home, ".clicoder", "harness"))})
	}
	ls = append(ls, Layer{Name: "project", FS: os.DirFS(filepath.Join(root, ".clicoder", "harness")), Project: true})
	return Assemble(ls)
}

// Assemble merges layers into a harness. It only reads from the layers' file systems.
func Assemble(layers []Layer) (Harness, error) {
	var h Harness
	for _, name := range order {
		s, err := lastFile(layers, name)
		if err != nil {
			return Harness{}, err
		}
		if s != "" {
			h.Static = append(h.Static, s)
		}
	}
	var err error
	if h.Settings, h.Warnings, err = mergeSettings(layers); err != nil {
		return Harness{}, err
	}
	lessons, err := lastFile(layers, "lessons.md")
	if err != nil {
		return Harness{}, err
	}
	skills, warns, err := loadSkills(layers)
	if err != nil {
		return Harness{}, err
	}
	h.Skills, h.Warnings = skills, append(h.Warnings, warns...)
	for _, s := range []string{lessonsSection(lessons), skillsSection(skills)} {
		if s != "" {
			h.Dynamic = append(h.Dynamic, s)
		}
	}
	h.Hash = hashOf(h)
	return h, nil
}

// Prefix is the request prefix a new session pins: these sections plus tools.
func (h Harness) Prefix(tools []model.ToolSpec) model.Prefix {
	return model.Prefix{
		System: append(slices.Clone(h.Static), h.Dynamic...), StaticCount: len(h.Static), Tools: tools,
	}
}

func embedded() fs.FS {
	sub, err := fs.Sub(defaults, "default")
	if err != nil {
		panic(err) // cannot happen: the directory is embedded at build time
	}
	return sub
}

// lastFile returns the trimmed content of name from the last layer that has it.
func lastFile(layers []Layer, name string) (string, error) {
	out := ""
	for _, l := range layers {
		b, err := readOpt(l, name)
		if err != nil {
			return "", err
		}
		if b != nil {
			out = strings.TrimSpace(string(b))
		}
	}
	return out, nil
}

// readOpt reads name from l; a missing file or layer gives nil, nil.
func readOpt(l Layer, name string) ([]byte, error) {
	if l.FS == nil {
		return nil, nil
	}
	b, err := fs.ReadFile(l.FS, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return b, nil
}

func hashOf(h Harness) string {
	settings, _ := json.Marshal(h.Settings) // plain struct: cannot fail
	parts := append(append(slices.Clone(h.Static), h.Dynamic...), string(settings))
	for _, name := range slices.Sorted(maps.Keys(h.Skills)) {
		parts = append(parts, name, h.Skills[name])
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}
