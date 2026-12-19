package tool

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// Resolve maps p (relative to root, or absolute) to an absolute path inside root.
// Symlinks in the existing part of the path are followed before the check.
func Resolve(root, p string) (string, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve root: %w", err)
	}
	abs := p
	if !filepath.IsAbs(p) {
		abs = filepath.Join(rootAbs, p)
	}
	abs = filepath.Clean(abs)
	if !inside(rootAbs, abs) {
		return "", fmt.Errorf("%w: %s", ErrOutsideRoot, p)
	}
	if !inside(realPath(rootAbs), realPath(abs)) {
		return "", fmt.Errorf("%w: %s (symlink)", ErrOutsideRoot, p)
	}
	return abs, nil
}

// inside reports whether p is root or below it (case-insensitive on Windows via filepath.Rel).
func inside(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// realPath resolves symlinks in the longest existing prefix of p.
func realPath(p string) string {
	rest := ""
	for cur := p; ; cur = filepath.Dir(cur) {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(r, rest)
		}
		if filepath.Dir(cur) == cur {
			return p
		}
		rest = filepath.Join(filepath.Base(cur), rest)
	}
}

// decode parses strict tool input: unknown fields and trailing data are rejected.
func decode(input []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(input))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%w: %v", ErrBadInput, err)
	}
	if dec.More() {
		return fmt.Errorf("%w: trailing data", ErrBadInput)
	}
	return nil
}

func required(name, v string) error {
	if v == "" {
		return fmt.Errorf("%w: %s is required", ErrBadInput, name)
	}
	return nil
}

// NewSet binds every tool to root.
func NewSet(root string) Set {
	return Set{Read: Read{Root: root}, Grep: Grep{Root: root}, Edit: Edit{Root: root}, Shell: Shell{Root: root}}
}
