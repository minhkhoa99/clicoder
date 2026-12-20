package tui

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// parseCommand reads a command file: an optional frontmatter between two "---" lines, whose
// "description:" is the description, then the prompt. Frontmatter never closed is part of the prompt.
func parseCommand(name, md string) Item {
	md = strings.TrimSpace(newlines(strings.TrimPrefix(md, "\uFEFF"))) // PowerShell 5.1 writes a BOM
	it := Item{Name: name, Kind: ItemCustom, Prompt: md}
	lines := strings.Split(md, "\n")
	isDelim := func(l string) bool { return strings.TrimSpace(l) == "---" }
	if !isDelim(lines[0]) {
		return it
	}
	end := slices.IndexFunc(lines[1:], isDelim) + 1
	if end == 0 {
		return it
	}
	for _, l := range lines[1:end] {
		if v, ok := strings.CutPrefix(l, "description:"); ok {
			it.Desc = strings.TrimSpace(v)
		}
	}
	it.Prompt = strings.TrimSpace(strings.Join(lines[end+1:], "\n"))
	return it
}

// expandArgs puts args in place of $ARGUMENTS; a prompt without it gets non-empty args after a blank line.
func expandArgs(prompt, args string) string {
	if strings.Contains(prompt, "$ARGUMENTS") {
		return strings.ReplaceAll(prompt, "$ARGUMENTS", args)
	}
	if args == "" {
		return prompt
	}
	return prompt + "\n\n" + args
}

// loadCommands reads <root>/.clicoder/commands/*.md under home, then project, so a project command
// replaces a global one of the same name. Unreadable folders and files are skipped. Sorted by name.
func loadCommands(project, home string) []Item {
	byName := map[string]Item{}
	for _, root := range []string{home, project} {
		if root == "" {
			continue
		}
		dir := filepath.Join(root, ".clicoder", "commands")
		ents, _ := os.ReadDir(dir) // a missing folder means no commands
		for _, e := range ents {
			name, ok := strings.CutSuffix(e.Name(), ".md")
			if !ok || e.IsDir() || !validCmdName(name) {
				continue
			}
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err == nil {
				byName[name] = parseCommand(name, string(b))
			}
		}
	}
	if len(byName) == 0 {
		return nil
	}
	out := make([]Item, 0, len(byName))
	for _, k := range slices.Sorted(maps.Keys(byName)) {
		out = append(out, byName[k])
	}
	return out
}

// validCmdName is a non-empty name of a-z, 0-9, "-" and "_".
func validCmdName(s string) bool {
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}
	return s != ""
}

// mergeCommands is builtin then custom sorted by name; a custom command named like a built-in is
// dropped with a notice.
func mergeCommands(builtin, custom []Item) ([]Item, []string) {
	out := slices.Clone(builtin)
	var notes []string
	custom = slices.SortedFunc(slices.Values(custom), func(a, b Item) int { return strings.Compare(a.Name, b.Name) })
	for _, c := range custom {
		if slices.ContainsFunc(builtin, func(b Item) bool { return b.Name == c.Name }) {
			notes = append(notes, "custom command /"+c.Name+" is shadowed by the built-in")
			continue
		}
		out = append(out, c)
	}
	return out, notes
}
