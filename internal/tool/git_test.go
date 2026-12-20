package tool

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// gitRepo makes a repo with one commit of a.txt = "one".
func gitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "t@x"},
		{"config", "user.name", "t"},
		{"config", "core.autocrlf", "false"},
	} {
		runGit(t, dir, args...)
	}
	writeFile(t, filepath.Join(dir, "a.txt"), "one\n")
	runGit(t, dir, "add", "a.txt")
	runGit(t, dir, "commit", "-q", "-m", "init")
	return dir
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func writeFile(t *testing.T, path, s string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGitStateClean(t *testing.T) {
	st, err := GitState(context.Background(), gitRepo(t))
	if err != nil || !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(st.Head) || len(st.Patch) != 0 || st.TooLarge {
		t.Fatalf("state %+v, err %v", st, err)
	}
}

func TestGitStateDirty(t *testing.T) {
	dir := gitRepo(t)
	writeFile(t, filepath.Join(dir, "a.txt"), "two\n")
	st, err := GitState(context.Background(), dir)
	if err != nil || !strings.Contains(string(st.Patch), "+two") {
		t.Fatalf("patch %q, err %v", st.Patch, err)
	}
}

func TestGitStateTooLarge(t *testing.T) {
	dir := gitRepo(t)
	writeFile(t, filepath.Join(dir, "a.txt"), strings.Repeat("x\n", 600_000))
	st, err := GitState(context.Background(), dir)
	if err != nil || !st.TooLarge || st.Patch != nil {
		t.Fatalf("tooLarge %v, patch %d bytes, err %v", st.TooLarge, len(st.Patch), err)
	}
}

func TestGitStateNotRepo(t *testing.T) {
	if _, err := GitState(context.Background(), t.TempDir()); !errors.Is(err, ErrNotRepo) {
		t.Fatalf("err = %v", err)
	}
}

func TestWorktreeRoundTrip(t *testing.T) {
	ctx, repo := context.Background(), gitRepo(t)
	writeFile(t, filepath.Join(repo, "a.txt"), "two\n")
	st, err := GitState(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "checkout", "--", "a.txt")
	dir := filepath.Join(t.TempDir(), "wt")
	if err := WorktreeAdd(ctx, repo, dir, st.Head); err != nil {
		t.Fatal(err)
	}
	if err := ApplyPatch(ctx, dir, st.Patch); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "a.txt"))
	orig, _ := os.ReadFile(filepath.Join(repo, "a.txt"))
	if string(got) != "two\n" || string(orig) != "one\n" {
		t.Fatalf("worktree %q, repo %q", got, orig)
	}
	if err := WorktreeRemove(ctx, repo, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("worktree dir still there: %v", err)
	}
	if n := strings.Count(strings.TrimSpace(runGit(t, repo, "worktree", "list")), "\n"); n != 0 {
		t.Fatalf("worktrees left: %d", n+1)
	}
}

func TestHasCommit(t *testing.T) {
	ctx, repo := context.Background(), gitRepo(t)
	st, err := GitState(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if !HasCommit(ctx, repo, st.Head) || HasCommit(ctx, repo, strings.Repeat("0", 40)) || HasCommit(ctx, repo, "--help") {
		t.Fatal("HasCommit wrong")
	}
}

// Removing a worktree must not follow links inside it into the user's files.
func TestWorktreeRemoveKeepsLinkTargets(t *testing.T) {
	ctx, repo := context.Background(), gitRepo(t)
	st, err := GitState(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	victim := t.TempDir()
	writeFile(t, filepath.Join(victim, "precious.txt"), "keep")
	dir := filepath.Join(t.TempDir(), "wt")
	if err := WorktreeAdd(ctx, repo, dir, st.Head); err != nil {
		t.Fatal(err)
	}
	linkDir(t, filepath.Join(dir, "deps"), victim)
	if err := WorktreeRemove(ctx, repo, dir); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(victim, "precious.txt")); err != nil || string(b) != "keep" {
		t.Fatalf("link target damaged: %q, %v", b, err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("worktree left: %v", err)
	}
}

func linkDir(t *testing.T, at, target string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", at, target).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v %s", err, out)
		}
		return
	}
	if err := os.Symlink(target, at); err != nil {
		t.Skip(err)
	}
}

// The patch must apply whatever the user's diff config says.
func TestGitStateIgnoresDiffConfig(t *testing.T) {
	ctx, repo := context.Background(), gitRepo(t)
	for _, kv := range [][]string{
		{"color.ui", "always"},
		{"color.diff", "always"},
		{"diff.noprefix", "true"},
		{"diff.mnemonicPrefix", "true"},
	} {
		runGit(t, repo, "config", kv[0], kv[1])
	}
	writeFile(t, filepath.Join(repo, "a.txt"), "two\n")
	st, err := GitState(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "wt")
	if err := WorktreeAdd(ctx, repo, dir, st.Head); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = WorktreeRemove(ctx, repo, dir) })
	if err := ApplyPatch(ctx, dir, st.Patch); err != nil {
		t.Fatalf("patch does not apply: %v\n%q", err, st.Patch)
	}
}

func TestGitStateSubdirNamesTop(t *testing.T) {
	repo := gitRepo(t)
	sub := filepath.Join(repo, "svc")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := GitState(context.Background(), sub)
	if !errors.Is(err, ErrNotTop) || !strings.Contains(err.Error(), "repository root") {
		t.Fatalf("err = %v", err)
	}
}

func TestReadCapped(t *testing.T) {
	b, over, err := readCapped(strings.NewReader("abcdef"), 4)
	if err != nil || !over || b != nil {
		t.Fatalf("over: %q %v %v", b, over, err)
	}
	b, over, err = readCapped(strings.NewReader("abcd"), 4)
	if err != nil || over || string(b) != "abcd" {
		t.Fatalf("at cap: %q %v %v", b, over, err)
	}
}
