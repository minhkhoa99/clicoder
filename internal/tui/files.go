package tui

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"
)

// maxFiles caps the "@" file list.
const maxFiles = 20000

// listFiles lists the project's files for "@", "/"-separated and sorted: git's list in a repository,
// otherwise a walk. Errors give nil.
func listFiles(ctx context.Context, root string) []string {
	if root == "" {
		return nil
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		if files := gitFiles(ctx, root); files != nil {
			return files
		}
	}
	return walkFiles(root, maxFiles)
}

// gitFiles is the tracked and untracked, not ignored, files of the repository at root.
func gitFiles(ctx context.Context, root string) []string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var files []string
	for p := range bytes.SplitSeq(out, []byte{0}) {
		if len(p) > 0 && len(files) < maxFiles {
			files = append(files, string(p))
		}
	}
	slices.Sort(files)
	return files
}

// walkFiles lists up to limit files under root, skipping .git, node_modules, .venv and .clicoder.
func walkFiles(root string, limit int) []string {
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil && p == root:
			return err
		case err != nil: // an unreadable folder or file is left out, not the whole list
			return nil
		case d.IsDir() && p != root && slices.Contains([]string{".git", "node_modules", ".venv", ".clicoder"}, d.Name()):
			return filepath.SkipDir
		case d.IsDir():
			return nil
		case len(files) >= limit:
			return filepath.SkipAll
		}
		rel, err := filepath.Rel(root, p)
		if err == nil {
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		return nil
	}
	slices.Sort(files)
	return files
}
