package tool

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Resolve maps p (relative to root, or absolute) to an absolute path inside root.
// Links below root (symlinks, junctions, mount points) are refused, not followed:
// since Go 1.23 EvalSymlinks no longer resolves junctions, so following is unreliable.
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
	if linked(rootAbs, abs) {
		return "", fmt.Errorf("%w: %s (link)", ErrOutsideRoot, p)
	}
	return abs, nil
}

// linked reports whether any existing component of abs below root is a link.
// Reparse points that are not links (cloud placeholders, dedup) have no Readlink target.
func linked(root, abs string) bool {
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == "." {
		return false
	}
	cur := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			return false // the rest does not exist yet
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return true
		}
		if fi.Mode()&os.ModeIrregular != 0 {
			if _, err := os.Readlink(cur); err == nil {
				return true
			}
		}
	}
	return false
}

// protected reports whether abs is inside a .git directory below root; writing there
// (config, hooks) would let later git commands run arbitrary programs. The part of abs that exists is
// resolved to its real names first: Windows also opens .git as "GIT~1", ".git." or ".git ".
func protected(root, abs string) bool {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return true
	}
	if real, err := filepath.EvalSymlinks(rootAbs); err == nil {
		rootAbs = real
	}
	p, rest := abs, []string(nil)
	for {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			p = real
			break
		}
		if filepath.Dir(p) == p {
			break
		}
		rest, p = append([]string{filepath.Base(p)}, rest...), filepath.Dir(p)
	}
	rel, err := filepath.Rel(rootAbs, p)
	if err != nil || !inside(rootAbs, p) {
		return true
	}
	for _, part := range append(strings.Split(rel, string(filepath.Separator)), rest...) {
		if strings.EqualFold(strings.TrimRight(part, ". "), ".git") {
			return true
		}
	}
	return false
}

// inside reports whether p is root or below it (case-insensitive on Windows via filepath.Rel).
func inside(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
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
	return Set{
		Read: Read{Root: root}, Grep: Grep{Root: root}, Edit: Edit{Root: root}, Shell: Shell{Root: root},
		Write: Write{Root: root}, Glob: Glob{Root: root},
	}
}
