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
	h, err := Assemble(stack(home, root))
	if err != nil || root == "" {
		return h, err
	}
	return withAgentsMD(h, root), nil
}

// withAgentsMD adds the project's AGENTS.md as the last cached section. It is project content, not a
// harness file, so the harness hash leaves it out. An unreadable file is a warning.
func withAgentsMD(h Harness, root string) Harness {
	b, err := fs.ReadFile(localFS{root: root}, "AGENTS.md") // a link could pull a file from outside the project
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		h.Warnings = append(h.Warnings, "AGENTS.md: "+err.Error())
	case strings.TrimSpace(string(b)) != "":
		h.Static = append(slices.Clip(h.Static), "# AGENTS.md\n\n"+strings.TrimSpace(string(b)))
	}
	return h
}

// LoadUser assembles only the layers the user owns: embedded and ~/.clicoder/harness.
// Settings from it are safe to act on without asking, unlike a cloned project's.
func LoadUser(home string) (Harness, error) {
	return Assemble(stack(home, ""))
}

// stack is the layers Load reads, lowest first; an empty root has no project layer.
func stack(home, root string) []Layer {
	ls := []Layer{{Name: "embedded", FS: embedded()}}
	if home != "" {
		ls = append(ls, Layer{Name: "global", FS: os.DirFS(filepath.Join(home, ".clicoder", "harness"))})
	}
	if root != "" && !sameDir(home, root) { // run from home: the project layer is the global one
		ls = append(ls, Layer{Name: "project", FS: localFS{root: root, rel: ".clicoder/harness"}, Project: true})
	}
	return ls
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
	if h.Profiles, warns, err = loadProfiles(layers); err != nil {
		return Harness{}, err
	}
	h.Warnings = append(append(h.Warnings, warns...), usableProfiles(h.Profiles, h.Settings.Tools)...)
	h.lessons, h.index = lessonsSection(lessons), skillsSection(skills)
	for _, s := range []string{h.lessons, h.index} {
		if s != "" {
			h.Dynamic = append(h.Dynamic, s)
		}
	}
	h.Hash = hashOf(h)
	return h, nil
}

// Prefix is the request prefix a new session pins: these sections plus tools. The skills
// index is left out when the skill tool is not among tools: it would name skills nothing loads.
func (h Harness) Prefix(tools []model.ToolSpec) model.Prefix {
	sys := slices.Clone(h.Static)
	if h.lessons != "" {
		sys = append(sys, h.lessons)
	}
	if h.index != "" && slices.ContainsFunc(tools, func(t model.ToolSpec) bool { return t.Name == "skill" }) {
		sys = append(sys, h.index)
	}
	return model.Prefix{System: sys, StaticCount: len(h.Static), Tools: tools}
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
	for _, name := range slices.Sorted(maps.Keys(h.Profiles)) {
		p, _ := json.Marshal(h.Profiles[name]) // plain struct: cannot fail
		parts = append(parts, name, string(p))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

func sameDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	fa, errA := os.Stat(a)
	fb, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(fa, fb)
}
