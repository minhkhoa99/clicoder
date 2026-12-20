package harness

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Env is the <env> block of facts that change between turns. Only the date, not the
// time: the block is re-sent only when it changes.
func Env(root string, now time.Time) string {
	return "<env>\ndate: " + now.Format("2006-01-02") + "\nos: " + runtime.GOOS +
		"\nroot: " + root + "\n" + gitLine(root) + "</env>"
}

func gitLine(root string) string {
	head, ok := gitHead(root)
	if !ok {
		return ""
	}
	if ref, ok := strings.CutPrefix(head, "ref: refs/heads/"); ok {
		return "git branch: " + ref + "\n"
	}
	if len(head) >= 7 {
		return "git: detached " + head[:7] + "\n"
	}
	return ""
}

// gitHead reads HEAD, following a worktree's .git file to its gitdir.
func gitHead(root string) (string, bool) {
	dir := filepath.Join(root, ".git")
	if b, err := os.ReadFile(dir); err == nil {
		gd, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
		if !ok {
			return "", false
		}
		if !filepath.IsAbs(gd) {
			gd = filepath.Join(root, gd)
		}
		dir = gd
	}
	b, err := os.ReadFile(filepath.Join(dir, "HEAD"))
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(b)), true
}
