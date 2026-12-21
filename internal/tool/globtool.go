package tool

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const maxGlob = 500

var globSchema = json.RawMessage(`{"type":"object","additionalProperties":false,"required":["pattern"],` +
	`"properties":{"pattern":{"type":"string"},"path":{"type":"string"}}}`)

// Spec describes glob to the model.
func (Glob) Spec() model.ToolSpec {
	return model.ToolSpec{
		Name:        "glob",
		Description: "List files matching a glob (*.go at any depth, src/**/*.go by path); dir/* lists a directory.",
		Schema:      globSchema,
	}
}

// Run lists the matching files under path (default the root), as sorted slash paths from the root.
func (g Glob) Run(ctx context.Context, input json.RawMessage) (string, error) {
	var a globArgs
	if err := decode(input, &a); err != nil {
		return "", err
	}
	if err := required("pattern", a.Pattern); err != nil {
		return "", err
	}
	if _, err := path.Match(a.Pattern, ""); err != nil {
		return "", fmt.Errorf("%w: glob %q: %v", ErrBadInput, a.Pattern, err)
	}
	start, err := Resolve(g.Root, cmpOrStr(a.Path, "."))
	if err != nil {
		return "", err
	}
	rootAbs, err := filepath.Abs(g.Root)
	if err != nil {
		return "", fmt.Errorf("glob: %w", err)
	}
	var out []string
	err = filepath.WalkDir(start, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil || ctx.Err() != nil:
			return cmpOrErr(err, ctx.Err())
		case d.IsDir() && skipDirs[d.Name()]:
			return filepath.SkipDir
		case d.IsDir():
			return nil
		}
		if rel, err := filepath.Rel(rootAbs, p); err == nil && globMatch(a.Pattern, filepath.ToSlash(rel)) {
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	return formatGlob(out), err
}

func formatGlob(out []string) string {
	if len(out) == 0 {
		return "no files match\n"
	}
	slices.Sort(out)
	more := ""
	if len(out) > maxGlob {
		more = "… " + strconv.Itoa(len(out)-maxGlob) + " more\n"
		out = out[:maxGlob]
	}
	return strings.Join(out, "\n") + "\n" + more
}
