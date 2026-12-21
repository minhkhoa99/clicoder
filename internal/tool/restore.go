package tool

import (
	"clicoder/internal/model"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Restore puts a file back as fb kept it: its old content (mode kept, folders made), or no file when the
// change created it, nor the folders it made. The log is read from disk, so its paths are checked as a
// tool's are: inside root, not protected.
func Restore(root string, fb model.FileBefore) error {
	p, err := Resolve(root, fb.Path)
	if err == nil && protected(root, p) {
		err = fmt.Errorf("%w: %s", ErrProtected, fb.Path)
	}
	switch {
	case err != nil:
		return fmt.Errorf("undo: %w", err)
	case fb.Skipped:
		return fmt.Errorf("%s: %w", fb.Path, ErrNotKept)
	case !fb.Existed:
		return removeNew(root, p, fb.Dir)
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(p); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("undo: %w", err)
	}
	if err := os.WriteFile(p, fb.Content, mode); err != nil {
		return fmt.Errorf("undo: %w", err)
	}
	return nil
}

// removeNew removes the file at p (already gone is fine), then its folders up to dir while they are empty.
func removeNew(root, p, dir string) error {
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("undo: %w", err)
	}
	if dir == "" {
		return nil
	}
	top, err := Resolve(root, dir)
	if err != nil {
		return fmt.Errorf("undo: %w", err)
	}
	rootAbs, _ := filepath.Abs(root)
	for d := filepath.Dir(p); d != rootAbs && inside(top, d); d = filepath.Dir(d) {
		if os.Remove(d) != nil { // not empty, or gone: the folders above stay too
			break
		}
	}
	return nil
}

// Changed reports whether the file was modified after since, or is gone though it existed. One the change
// created that is gone again is unchanged: there is nothing to overwrite.
func Changed(fb model.FileBefore, since time.Time) bool {
	info, err := os.Stat(fb.Path)
	if err != nil {
		return fb.Existed || !errors.Is(err, fs.ErrNotExist)
	}
	return info.ModTime().After(since)
}
