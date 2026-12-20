package tui

import (
	"bufio"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// maxFiles caps the "@" file list.
const maxFiles = 20000

// listFiles lists the project's files for "@", "/"-separated and sorted: git's list inside a
// repository, otherwise a walk. Errors give nil.
func listFiles(ctx context.Context, root string) []string {
	if root == "" {
		return nil
	}
	if inRepo(root) {
		if files := gitFiles(ctx, root, maxFiles); files != nil {
			return files
		}
	}
	return walkFiles(root, maxFiles)
}

// inRepo reports whether dir or a folder above it holds .git, so no git process runs elsewhere.
func inRepo(dir string) bool {
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		up := filepath.Dir(dir)
		if up == dir {
			return false
		}
		dir = up
	}
}

// gitFiles is up to limit tracked and untracked, not ignored, files under root, relative to it. It
// reads git's output as it comes and stops git at the limit, so a huge repository costs no more.
func gitFiles(ctx context.Context, root string, limit int) []string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	cmd.Dir = root
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil
	}
	r := bufio.NewReader(out)
	var files []string
	for len(files) < limit {
		p, err := r.ReadString(0)
		if p = strings.TrimSuffix(p, "\x00"); p != "" {
			files = append(files, p)
		}
		if err != nil {
			break
		}
	}
	full := len(files) >= limit
	if full {
		cancel() // stop git; Wait then reports the kill, which is expected here
	}
	if err := cmd.Wait(); err != nil && !full {
		return nil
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
