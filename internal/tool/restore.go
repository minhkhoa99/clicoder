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
// change created it.
func Restore(fb model.FileBefore) error {
	switch {
	case fb.Skipped:
		return fmt.Errorf("%s: %w", fb.Path, ErrNotKept)
	case !fb.Existed:
		if err := os.Remove(fb.Path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("undo: %w", err)
		}
		return nil
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(fb.Path); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(fb.Path), 0o755); err != nil {
		return fmt.Errorf("undo: %w", err)
	}
	if err := os.WriteFile(fb.Path, fb.Content, mode); err != nil {
		return fmt.Errorf("undo: %w", err)
	}
	return nil
}

// Changed reports whether the file at path is gone or was modified after since.
func Changed(path string, since time.Time) bool {
	info, err := os.Stat(path)
	return err != nil || info.ModTime().After(since)
}
