package evolve

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

const maxLessons = 60

var (
	layerNames = []string{"guardrails.md", "harness.json", "lessons.md", "system.md", "tools.md"}
	hashName   = regexp.MustCompile(`^[0-9a-f]{12}$`)
)

// LayerHash identifies a harness directory's files: the first 12 hex digits of SHA-256
// over the sorted paths and contents.
func LayerHash(dir string) (string, error) {
	files, err := layerFiles(dir)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, f := range files {
		b, err := read(dir, f)
		if err != nil {
			return "", err
		}
		h.Write([]byte(f + "\x00"))
		h.Write(append(b, 0))
	}
	return hex.EncodeToString(h.Sum(nil))[:12], nil
}

// Snapshot saves the layer under history/<hash>/ unless it is already there.
func Snapshot(dir string) (string, error) {
	hash, err := LayerHash(dir)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(dir, "history", hash)
	if _, err := os.Stat(dest); err == nil {
		return hash, nil
	}
	tmp := dest + ".tmp"
	if err := errors.Join(os.RemoveAll(tmp), os.MkdirAll(tmp, 0o755), CopyLayer(dir, tmp)); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dest); err != nil {
		return "", fmt.Errorf("snapshot: %w", err)
	}
	return hash, nil
}

// Apply writes a candidate's file and adds its lesson to lessons.md.
func Apply(dir string, c Candidate) error {
	if err := write(dir, c.File, []byte(c.Content)); err != nil {
		return err
	}
	if strings.TrimSpace(c.Lesson) == "" {
		return nil
	}
	old, err := read(dir, "lessons.md")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return write(dir, "lessons.md", []byte(AddLesson(string(old), c.Lesson)))
}

// ApplyOver is Apply for a layer that inherits lessons: when it has no lessons.md yet,
// the inherited lessons are written first, since its own file replaces the inherited one.
func ApplyOver(dir string, c Candidate, inherited string) error {
	if strings.TrimSpace(c.Lesson) != "" && strings.TrimSpace(inherited) != "" {
		if _, err := read(dir, "lessons.md"); errors.Is(err, fs.ErrNotExist) {
			if err := write(dir, "lessons.md", []byte(AddLesson(inherited, ""))); err != nil {
				return err
			}
		}
	}
	return Apply(dir, c)
}

// AddLesson appends lesson to lessons text, dropping blank lines and duplicates (case and
// surrounding space ignored) and keeping the newest 60 lines. Pure.
func AddLesson(text, lesson string) string {
	seen := map[string]bool{}
	var kept []string
	for _, l := range append(strings.Split(text, "\n"), lesson) {
		l = strings.TrimSpace(l)
		key := strings.ToLower(l)
		if l == "" || seen[key] {
			continue
		}
		seen[key], kept = true, append(kept, l)
	}
	kept = kept[max(0, len(kept)-maxLessons):]
	if len(kept) == 0 {
		return ""
	}
	return strings.Join(kept, "\n") + "\n"
}

// Restore replaces the layer's files with the snapshot saved under hash; other files and
// history/ stay. An unknown hash changes nothing.
func Restore(dir, hash string) error {
	snap := filepath.Join(dir, "history", hash)
	if !hashName.MatchString(hash) {
		return fmt.Errorf("%q: %w", hash, ErrNoSnapshot)
	}
	if fi, err := os.Stat(snap); err != nil || !fi.IsDir() {
		return fmt.Errorf("%s: %w", hash, ErrNoSnapshot)
	}
	current, err := layerFiles(dir)
	if err != nil {
		return err
	}
	for _, f := range current {
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(f))); err != nil {
			return fmt.Errorf("rollback: %w", err)
		}
	}
	return CopyLayer(snap, dir)
}

// CopyLayer copies the layer files of src into dst; a missing src copies nothing.
func CopyLayer(src, dst string) error {
	files, err := layerFiles(src)
	if err != nil {
		return err
	}
	for _, f := range files {
		b, err := read(src, f)
		if err != nil {
			return err
		}
		if err := write(dst, f, b); err != nil {
			return err
		}
	}
	return nil
}

// layerFiles lists the harness files in dir as slash paths, sorted.
func layerFiles(dir string) ([]string, error) {
	var files []string
	for _, n := range layerNames {
		if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
			files = append(files, n)
		}
	}
	for _, sub := range []struct{ dir, ext string }{{"profiles", ".json"}, {"skills", ".md"}} {
		if err := noLinks(dir, sub.dir); err != nil {
			return nil, err
		}
		entries, err := os.ReadDir(filepath.Join(dir, sub.dir))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		for _, e := range entries {
			if e.Type().IsRegular() && strings.HasSuffix(e.Name(), sub.ext) {
				files = append(files, path.Join(sub.dir, e.Name()))
			}
		}
	}
	return files, nil
}

func read(dir, rel string) ([]byte, error) {
	if err := noLinks(dir, rel); err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
}

func write(dir, rel string, b []byte) error {
	if err := noLinks(dir, rel); err != nil {
		return err
	}
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
}

// noLinks fails when the layer's parent, the layer or any part of rel exists as a link,
// so evolve never reads or writes outside the harness through one.
func noLinks(dir, rel string) error {
	cur := filepath.Dir(dir)
	parts := append([]string{filepath.Base(dir)}, strings.Split(rel, "/")...)
	for i := -1; i < len(parts); i++ {
		if i >= 0 {
			cur = filepath.Join(cur, parts[i])
		}
		fi, err := os.Lstat(cur)
		if err != nil {
			return nil // what does not exist yet is not a link
		}
		if fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return fmt.Errorf("%s: %w", cur, ErrLink)
		}
	}
	return nil
}
