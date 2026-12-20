package harness

import (
	"clicoder/internal/model"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
)

const (
	maxLessons    = 60
	minTaskBudget = 20000 // API minimum for task_budget.total
)

var skillName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// mergeSettings applies each layer's harness.json per top-level key. deny only grows;
// the project layer may not change allow (a cloned repo could auto-run anything).
func mergeSettings(layers []Layer) (Settings, []string, error) {
	var s Settings
	var warns []string
	for _, l := range layers {
		b, err := readOpt(l, "harness.json")
		if err != nil {
			return Settings{}, nil, err
		}
		if b == nil {
			continue
		}
		var sl settingsLayer
		if err := json.Unmarshal(b, &sl); err != nil {
			return Settings{}, nil, fmt.Errorf("%s harness.json: %w: %v", l.Name, ErrBadSettings, err)
		}
		if l.Project && sl.Allow != nil {
			sl.Allow = nil
			warns = append(warns, "project harness.json: allow ignored; put allow patterns in ~/.clicoder/harness/harness.json")
		}
		s = apply(s, sl)
		if err := validate(s); err != nil {
			return Settings{}, nil, fmt.Errorf("%s harness.json: %w: %v", l.Name, ErrBadSettings, err)
		}
	}
	return s, warns, nil
}

func apply(s Settings, l settingsLayer) Settings {
	set(&s.Model, l.Model)
	set(&s.Effort, l.Effort)
	set(&s.Tools, l.Tools)
	set(&s.Allow, l.Allow)
	set(&s.TaskBudget, l.TaskBudget)
	set(&s.ContextWindow, l.ContextWindow)
	if l.Deny != nil {
		for _, d := range *l.Deny {
			if !slices.Contains(s.Deny, d) {
				s.Deny = append(s.Deny, d)
			}
		}
	}
	return s
}

func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}

func validate(s Settings) error {
	switch {
	case s.Model == "":
		return fmt.Errorf("model is empty")
	case !model.ValidEffort(s.Effort):
		return fmt.Errorf("effort %q is not low|medium|high|xhigh|max", s.Effort)
	case s.TaskBudget != 0 && s.TaskBudget < minTaskBudget:
		return fmt.Errorf("taskBudget %d: use 0 (off) or at least %d", s.TaskBudget, minTaskBudget)
	case s.ContextWindow < 0:
		return fmt.Errorf("contextWindow %d is negative", s.ContextWindow)
	}
	return nil
}

// lessonsSection keeps the last maxLessons non-empty lines: evolve appends new lessons.
func lessonsSection(text string) string {
	var lines []string
	for l := range strings.Lines(text) {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	lines = lines[max(0, len(lines)-maxLessons):]
	return "Lessons from earlier sessions:\n" + strings.Join(lines, "\n")
}

// loadSkills reads skills/<name>.md from every layer; later layers override by name.
func loadSkills(layers []Layer) (map[string]string, []string, error) {
	skills := map[string]string{}
	var warns []string
	for _, l := range layers {
		w, err := layerSkills(l, skills)
		if err != nil {
			return nil, nil, err
		}
		warns = append(warns, w...)
	}
	return skills, warns, nil
}

// layerSkills adds l's skills to skills and returns warnings for names it skipped.
func layerSkills(l Layer, skills map[string]string) ([]string, error) {
	if l.FS == nil {
		return nil, nil
	}
	entries, err := fs.ReadDir(l.FS, "skills")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil // no skills dir in this layer
	}
	if err != nil {
		return nil, err
	}
	var warns []string
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".md")
		switch {
		case e.IsDir() || !ok:
			continue
		case !skillName.MatchString(name):
			warns = append(warns, l.Name+" skills/"+e.Name()+": skill names use a-z, 0-9 and -; skipped")
			continue
		}
		b, err := fs.ReadFile(l.FS, "skills/"+e.Name())
		if err != nil {
			return nil, err
		}
		skills[name] = strings.TrimSpace(string(b))
	}
	return warns, nil
}

// skillsSection lists each skill's name and first line, sorted by name.
func skillsSection(skills map[string]string) string {
	if len(skills) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Skills (load one with the skill tool):")
	for _, name := range slices.Sorted(maps.Keys(skills)) {
		b.WriteString("\n- " + name + ": " + firstLine(skills[name]))
	}
	return b.String()
}

func firstLine(s string) string {
	for l := range strings.Lines(s) {
		if l = strings.TrimSpace(strings.TrimLeft(l, "# ")); l != "" {
			return l
		}
	}
	return ""
}
