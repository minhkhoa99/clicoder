package tool

import (
	"bufio"
	"bytes"
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const maxMatches = 200

var skipDirs = map[string]bool{".git": true, ".clicoder": true, "node_modules": true}

var grepSchema = json.RawMessage(`{"type":"object","additionalProperties":false,"required":["pattern"],` +
	`"properties":{"pattern":{"type":"string"},"path":{"type":"string"},"glob":{"type":"string"}}}`)

// Spec describes grep to the model.
func (Grep) Spec() model.ToolSpec {
	return model.ToolSpec{
		Name: "grep",
		Description: "Search files with a Go regexp. Optional path (file or dir) and glob: " +
			"*.go = names at any depth, src/**/*.go = paths.",
		Schema: grepSchema,
	}
}

// Run returns "path:line:text" for up to 200 matches.
func (g Grep) Run(ctx context.Context, input json.RawMessage) (string, error) {
	var a grepArgs
	if err := decode(input, &a); err != nil {
		return "", err
	}
	if err := required("pattern", a.Pattern); err != nil {
		return "", err
	}
	re, err := regexp.Compile(a.Pattern)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrBadInput, err)
	}
	start, err := Resolve(g.Root, cmpOrStr(a.Path, "."))
	if err != nil {
		return "", err
	}
	glob := cmpOrStr(a.Glob, "*")
	if _, err := path.Match(glob, ""); err != nil {
		return "", fmt.Errorf("%w: glob %q: %v", ErrBadInput, glob, err)
	}
	rootAbs, err := filepath.Abs(g.Root)
	if err != nil {
		return "", fmt.Errorf("grep: %w", err)
	}
	scan := &grepScan{root: rootAbs, re: re, glob: glob}
	err = filepath.WalkDir(start, func(p string, d fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return cmpOrErr(err, ctx.Err())
		}
		return scan.visit(p, d)
	})
	return formatMatches(scan.out), err
}

// visit greps one walk entry; it stops the walk at maxMatches.
func (s *grepScan) visit(p string, d fs.DirEntry) error {
	if d.IsDir() {
		if skipDirs[d.Name()] {
			return filepath.SkipDir
		}
		return nil
	}
	if rel, err := filepath.Rel(s.root, p); err == nil && globMatch(s.glob, filepath.ToSlash(rel)) {
		s.out = grepFile(s.root, p, s.re, s.out)
	}
	if len(s.out) >= maxMatches {
		return fs.SkipAll
	}
	return nil
}

func grepFile(root, p string, re *regexp.Regexp, out []string) []string {
	data, err := os.ReadFile(p)
	if err != nil || bytes.IndexByte(data[:min(len(data), 8<<10)], 0) >= 0 {
		return out
	}
	rel, _ := filepath.Rel(root, p)
	rel = filepath.ToSlash(rel)
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	for n := 1; sc.Scan() && len(out) < maxMatches; n++ {
		if re.Match(sc.Bytes()) {
			out = append(out, rel+":"+strconv.Itoa(n)+":"+sc.Text())
		}
	}
	return out
}

func formatMatches(out []string) string {
	switch {
	case len(out) == 0:
		return "no matches\n"
	case len(out) >= maxMatches:
		return strings.Join(out, "\n") + "\n[stopped at 200 matches; narrow the pattern or path]\n"
	}
	return strings.Join(out, "\n") + "\n"
}

func cmpOrStr(v, def string) string {
	if v != "" {
		return v
	}
	return def
}

func cmpOrErr(a, b error) error {
	if a != nil {
		return a
	}
	return b
}
