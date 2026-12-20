package evolve

import (
	"clicoder/internal/agent"
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	reflectMaxTokens = 64000
	maxContent       = 16 << 10
	maxLesson        = 200
	maxTaskShown     = 4 << 10
)

var skillFile = regexp.MustCompile(`^skills/[a-z0-9][a-z0-9-]*\.md$`)

// Reflect asks the model for at most in.K harness edits. It returns the valid candidates,
// a warning per dropped one, and the request's usage.
func Reflect(ctx context.Context, p agent.Provider, in ReflectInput) ([]Candidate, []string, model.Usage, error) {
	msg := model.Message{Role: model.RoleUser, Blocks: []model.Block{{Kind: model.BlockText, Text: reflectInput(in)}}}
	req := model.Request{
		Model: in.Model, Effort: in.Effort, System: []string{reflectSystem(in.K)}, StaticCount: 1,
		Messages: []model.Message{msg}, MaxTokens: reflectMaxTokens,
	}
	resp, err := p.Stream(ctx, req, func(string) {})
	if err != nil {
		return nil, nil, resp.Usage, fmt.Errorf("reflect: %w", err)
	}
	cs, warns := parseCandidates(text(resp.Message), in.K)
	return cs, warns, resp.Usage, nil
}

func reflectSystem(k int) string {
	return fmt.Sprintf("You improve a coding agent's harness: the instruction files it runs with. "+
		"You get metrics from its recent sessions and the current files. "+
		"Propose at most %d edits that would let the agent reach the same result with fewer tokens and fewer steps, "+
		"and tests no worse. Each edit replaces one whole file. "+
		"Files you may edit: system.md, tools.md, skills/<name>.md. "+
		"Keep files short; remove more than you add when you can. "+
		"Each file is at most 16 KiB; each lesson is one line of at most 200 characters. Reply with JSON only: "+
		`{"candidates":[{"file":"tools.md","content":"<full new file>","reason":"<one sentence>",`+
		`"lesson":"<one line for lessons.md>"}]}. Reply {"candidates":[]} when nothing would help.`, k)
}

// reflectInput lays out metrics, the replayed task, tool errors and the current files. Pure.
func reflectInput(in ReflectInput) string {
	var sb strings.Builder
	sb.WriteString("Sessions:\n")
	for _, m := range in.Metrics {
		fmt.Fprintf(&sb, "- %s: %d turns, %d steps, %d tokens, %d tool errors, %d corrections, tests %s\n",
			m.ID, m.Turns, m.Steps, Weighted(m.Usage), m.ToolErrors, m.Corrections, tests(m.Tests))
	}
	fmt.Fprintf(&sb, "\nFirst task:\n%s\n\nTool errors:\n", clip(in.Task, maxTaskShown))
	for _, m := range in.Metrics {
		for _, e := range m.Errors {
			sb.WriteString("- " + e + "\n")
		}
	}
	sb.WriteString("\nCurrent files:\n")
	for _, name := range slices.Sorted(maps.Keys(in.Files)) {
		fmt.Fprintf(&sb, "<file name=%q>\n%s\n</file>\n", name, in.Files[name])
	}
	return sb.String()
}

func tests(ts []model.TestStatus) string {
	if len(ts) == 0 {
		return "none"
	}
	names := make([]string, len(ts))
	for i, t := range ts {
		names[i] = testName(t)
	}
	return strings.Join(names, " ")
}

// parseCandidates reads the first JSON object in text that has a candidates list, so
// prose or code fences around it do not matter, and keeps the first k valid candidates;
// each invalid one is dropped with a warning. Pure.
func parseCandidates(text string, k int) ([]Candidate, []string) {
	list, ok := findProposals(text)
	if !ok {
		return nil, []string{"reflect reply is not the JSON asked for; nothing to try"}
	}
	var cs []Candidate
	var warns []string
	for _, c := range list {
		if err := check(c); err != "" {
			warns = append(warns, fmt.Sprintf("candidate for %q dropped: %s", c.File, err))
			continue
		}
		if len(cs) < k {
			cs = append(cs, c)
		}
	}
	return cs, warns
}

// findProposals decodes from each "{" in turn until one starts a {"candidates":[...]} object.
func findProposals(text string) ([]Candidate, bool) {
	for i := strings.Index(text, "{"); i >= 0; {
		var r proposals
		if json.NewDecoder(strings.NewReader(text[i:])).Decode(&r) == nil && r.Candidates != nil {
			return *r.Candidates, true
		}
		next := strings.Index(text[i+1:], "{")
		if next < 0 {
			break
		}
		i += next + 1
	}
	return nil, false
}

// check returns why c may not be applied, or "".
func check(c Candidate) string {
	switch {
	case c.File != "system.md" && c.File != "tools.md" && !skillFile.MatchString(c.File):
		return "only system.md, tools.md and skills/<name>.md may be edited"
	case strings.TrimSpace(c.Content) == "" || len(c.Content) > maxContent:
		return fmt.Sprintf("content must be 1..%d bytes", maxContent)
	case strings.TrimSpace(c.Reason) == "":
		return "no reason"
	case strings.ContainsAny(c.Lesson, "\r\n") || utf8.RuneCountInString(c.Lesson) > maxLesson:
		return fmt.Sprintf("lesson must be one line of at most %d characters", maxLesson)
	}
	return ""
}
