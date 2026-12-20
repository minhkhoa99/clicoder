package tool

import (
	"bytes"
	"clicoder/internal/model"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// maxPatch caps the uncommitted diff a session keeps; a bigger one is not replayable.
const maxPatch = 1 << 20

// GitState reads HEAD and the uncommitted diff of tracked files at root.
func GitState(ctx context.Context, root string) (model.GitState, error) {
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		return model.GitState{}, fmt.Errorf("%s: %w", root, ErrNotRepo)
	}
	head, err := git(ctx, root, nil, "rev-parse", "HEAD")
	if err != nil {
		return model.GitState{}, err
	}
	// Explicit flags: user config (color, external diff, textconv, prefixes) must not
	// change a patch that git apply reads later.
	patch, err := git(ctx, root, nil, "diff", "HEAD", "--binary", "--no-color", "--no-ext-diff", "--no-textconv",
		"--src-prefix=a/", "--dst-prefix=b/")
	if err != nil {
		return model.GitState{}, err
	}
	st := model.GitState{Head: strings.TrimSpace(string(head))}
	if len(patch) > maxPatch {
		st.TooLarge = true
		return st, nil
	}
	if len(patch) > 0 {
		st.Patch = patch
	}
	return st, nil
}

// HasCommit reports whether head names a commit in repo.
func HasCommit(ctx context.Context, repo, head string) bool {
	if strings.HasPrefix(head, "-") {
		return false
	}
	_, err := git(ctx, repo, nil, "cat-file", "-e", head+"^{commit}")
	return err == nil
}

// WorktreeAdd checks out head into a new detached worktree at dir.
func WorktreeAdd(ctx context.Context, repo, dir, head string) error {
	_, err := git(ctx, repo, nil, "worktree", "add", "--detach", dir, head)
	return err
}

// WorktreeRemove deletes the worktree at dir, then prunes git's record of it. The files go
// first, with os.RemoveAll, which removes links without following them; `git worktree
// remove` on Windows follows junctions and would delete what they point at.
func WorktreeRemove(ctx context.Context, repo, dir string) error {
	err := os.RemoveAll(dir)
	_, perr := git(ctx, repo, nil, "worktree", "prune")
	return errors.Join(err, perr)
}

// ApplyPatch applies a diff from GitState in dir. An empty patch does nothing.
func ApplyPatch(ctx context.Context, dir string, patch []byte) error {
	if len(patch) == 0 {
		return nil
	}
	_, err := git(ctx, dir, patch, "apply", "--binary")
	return err
}

// git runs git in dir directly, not through the shell, and returns stdout.
func git(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}
