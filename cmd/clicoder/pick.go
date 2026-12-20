package main

import (
	"clicoder/internal/session"
	"clicoder/internal/ui"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const pickMax = 20

// subcommand splits `resume|fork [id] [flags]` off args; Name is "" for a plain run.
func subcommand(args []string) (subCmd, []string) {
	if len(args) == 0 || args[0] != "resume" && args[0] != "fork" {
		return subCmd{}, args
	}
	sc, rest := subCmd{Name: args[0]}, args[1:]
	if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		sc.ID, rest = rest[0], rest[1:]
	}
	return sc, rest
}

// pickSession returns the session to run: id, or one the user picks; for fork, a new copy of it.
// "" means the user picked nothing.
func pickSession(ctx context.Context, sc subCmd, dir string, term *ui.Prompter) (string, error) {
	id := sc.ID
	if id == "" {
		list, err := session.List(dir)
		if err != nil {
			return "", err
		}
		if id, err = pick(ctx, term, list); err != nil || id == "" {
			return "", err
		}
	}
	if id != filepath.Base(id) || strings.ContainsAny(id, `/\`) {
		return "", fmt.Errorf("%q: %w", id, errBadSessionID)
	}
	if sc.Name != "fork" {
		return id, nil
	}
	nid, err := session.Fork(dir, id)
	if err == nil {
		fmt.Fprintf(term.Out, "forked %s as %s\n", id, nid)
	}
	return nid, err
}

// pick lists the newest sessions and reads a number; Enter or EOF picks nothing.
func pick(ctx context.Context, term *ui.Prompter, list []session.Summary) (string, error) {
	if len(list) == 0 {
		fmt.Fprintln(term.Out, "no sessions in this project yet")
		return "", nil
	}
	list = list[:min(len(list), pickMax)]
	fmt.Fprint(term.Out, pickList(list, time.Local))
	fmt.Fprintln(term.Out, "session number? (Enter cancels)")
	line, err := term.ReadLine(ctx)
	if errors.Is(err, io.EOF) || err == nil && strings.TrimSpace(line) == "" {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	n, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || n < 1 || n > len(list) {
		return "", fmt.Errorf("%w: %q", errBadPick, strings.TrimSpace(line))
	}
	return list[n-1].ID, nil
}

// pickList renders one line per session. Pure.
func pickList(list []session.Summary, loc *time.Location) string {
	var b strings.Builder
	for i, s := range list {
		task, _, _ := strings.Cut(strings.TrimSpace(s.Task), "\n")
		if r := []rune(task); len(r) > 60 {
			task = string(r[:59]) + "…"
		}
		fmt.Fprintf(&b, "%3d  %s  %-18s %s\n", i+1, s.At.In(loc).Format("2006-01-02 15:04"), s.Model, task)
	}
	return b.String()
}
