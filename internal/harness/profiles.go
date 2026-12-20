package harness

import (
	"bytes"
	"clicoder/internal/model"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
)

const (
	defaultProfileEffort = "low"
	defaultProfileSteps  = 30
	maxProfileSteps      = 50 // the main agent's own step limit
)

// ProfilePrefix is the prefix a subagent with profile p starts from: the harness prefix
// for its tools, plus the profile's prompt as the last section.
func (h Harness) ProfilePrefix(p Profile, tools []model.ToolSpec) model.Prefix {
	pre := h.Prefix(tools)
	if p.Prompt != "" {
		pre.System = append(pre.System, p.Prompt)
	}
	return pre
}

// loadProfiles reads profiles/<name>.json from every layer; a later layer replaces a
// profile of the same name whole.
func loadProfiles(layers []Layer) (map[string]Profile, []string, error) {
	out := map[string]Profile{}
	var warns []string
	for _, l := range layers {
		w, err := layerProfiles(l, out)
		if err != nil {
			return nil, nil, err
		}
		warns = append(warns, w...)
	}
	return out, warns, nil
}

func layerProfiles(l Layer, out map[string]Profile) ([]string, error) {
	if l.FS == nil {
		return nil, nil
	}
	entries, err := fs.ReadDir(l.FS, "profiles")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var warns []string
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		switch {
		case e.IsDir() || !ok:
			continue
		case !skillName.MatchString(name):
			warns = append(warns, l.Name+" profiles/"+e.Name()+": profile names use a-z, 0-9 and -; skipped")
			continue
		}
		p, err := readProfile(l, e.Name())
		if err != nil {
			return nil, err
		}
		out[name] = p
	}
	return warns, nil
}

// readProfile decodes, defaults and validates one profile file.
func readProfile(l Layer, file string) (Profile, error) {
	where := l.Name + " profiles/" + file
	b, err := fs.ReadFile(l.FS, "profiles/"+file)
	if err != nil {
		return Profile{}, err
	}
	var p Profile
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return Profile{}, fmt.Errorf("%s: %w: %w", where, ErrBadProfile, err)
	}
	p.Prompt = strings.TrimSpace(p.Prompt)
	if p.Effort == "" {
		p.Effort = defaultProfileEffort
	}
	if p.MaxSteps == 0 {
		p.MaxSteps = defaultProfileSteps
	}
	switch {
	case !model.ValidEffort(p.Effort):
		return Profile{}, fmt.Errorf("%s: %w: effort %q is not low|medium|high|xhigh|max", where, ErrBadProfile, p.Effort)
	case p.TaskBudget != 0 && p.TaskBudget < minTaskBudget:
		return Profile{}, fmt.Errorf("%s: %w: taskBudget: use 0 or at least %d", where, ErrBadProfile, minTaskBudget)
	case p.MaxSteps < 0 || p.MaxSteps > maxProfileSteps:
		return Profile{}, fmt.Errorf("%s: %w: maxSteps must be 0..%d", where, ErrBadProfile, maxProfileSteps)
	}
	return p, nil
}

// usableProfiles drops profiles with no tool among enabled, so the task tool never offers a
// profile whose every call would fail.
func usableProfiles(ps map[string]Profile, enabled []string) []string {
	var warns []string
	for _, name := range slices.Sorted(maps.Keys(ps)) {
		if !slices.ContainsFunc(ps[name].Tools, func(t string) bool { return t != "task" && slices.Contains(enabled, t) }) {
			delete(ps, name)
			warns = append(warns, "profile "+name+": none of its tools are enabled in harness.json; skipped")
		}
	}
	return warns
}
