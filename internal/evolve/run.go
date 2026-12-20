package evolve

import (
	"clicoder/internal/harness"
	"clicoder/internal/model"
	"clicoder/internal/tool"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// Run learns from sessions, probes up to o.K candidate edits and adopts the best one
// that beats the session's own first turn, after the user confirms (unless o.Yes).
func Run(ctx context.Context, o Options, d Deps) error {
	if _, err := tool.GitState(ctx, o.Root); err != nil {
		return fmt.Errorf("evolve needs a git repository: %w", err)
	}
	if o.Budget < minShare { // not even one probe fits: spend nothing on reflect
		return fmt.Errorf("%w: --budget %d is below one probe's %d", ErrBudget, o.Budget, minShare)
	}
	logs, err := selectSessions(o)
	if err != nil {
		return err
	}
	base, err := replayable(ctx, o.Root, logs)
	if err != nil {
		return err
	}
	files, err := harness.Effective(o.Home, o.Root)
	if err != nil {
		return err
	}
	inherited, err := harness.Effective(below(o), "")
	if err != nil {
		return err
	}
	r := &probeRun{
		o: o, d: d, base: base, runID: time.Now().UTC().Format("20060102-150405"),
		lessons: inherited["lessons.md"], remove: tool.WorktreeRemove,
	}
	cs, u, err := r.reflect(ctx, logs, files)
	if err != nil || len(cs) == 0 {
		return err
	}
	if r.pool = o.Budget - Weighted(u); r.pool/len(cs) < minShare {
		return fmt.Errorf("%w: %d tokens left for %d probes; raise --budget or lower --k", ErrBudget, r.pool, len(cs))
	}
	outs, err := r.probeAll(ctx, cs)
	if err != nil {
		return err
	}
	fmt.Fprint(d.Out, "\n"+Table(base.Stats, outs))
	win := Pick(base.Stats, outs)
	if win < 0 {
		fmt.Fprintln(d.Out, "No candidate beat the baseline; harness unchanged.")
		return nil
	}
	return r.adopt(outs[win].Candidate, files[outs[win].Candidate.File])
}

// reflect asks for candidates and prints why any were dropped; none prints "nothing to try".
func (r *probeRun) reflect(ctx context.Context, logs []sessionLog, files map[string]string,
) ([]Candidate, model.Usage, error) {
	o, d, b := r.o, r.d, r.base
	ms := make([]Metrics, 0, len(logs))
	for _, l := range logs {
		ms = append(ms, Collect(l.ID, l.Events))
	}
	in := ReflectInput{Model: b.Model, Effort: b.Effort, K: o.K, Metrics: ms, Task: b.Task, Files: files}
	rec := &recorder{inner: d.Provider}
	cs, warns, u, err := Reflect(ctx, rec, in)
	if lerr := r.logReflect(rec); lerr != nil {
		fmt.Fprintln(d.Out, "warning: reflect request not logged: "+lerr.Error())
	}
	for _, w := range warns {
		fmt.Fprintln(d.Out, "warning: "+w)
	}
	if err == nil && len(cs) == 0 {
		fmt.Fprintln(d.Out, "nothing to try")
	}
	return cs, u, err
}

// adopt shows the winning edit, asks, then snapshots, writes and snapshots again.
func (r *probeRun) adopt(c Candidate, old string) error {
	o, d := r.o, r.d
	fmt.Fprintf(d.Out, "\n%s:\n%s\nReason: %s\nLesson: %s\n", c.File, Diff(old, c.Content), c.Reason, c.Lesson)
	if !o.Yes {
		ok, err := d.Confirm(fmt.Sprintf("Adopt %s? [y/N] ", c.File))
		if err != nil || !ok {
			fmt.Fprintln(d.Out, "Harness unchanged.")
			return err
		}
	}
	dir := targetLayer(o)
	before, err := Snapshot(dir)
	if err != nil {
		return err
	}
	if err := ApplyOver(dir, c, r.lessons); err != nil {
		return err
	}
	after, err := Snapshot(dir)
	if err != nil {
		return err
	}
	fmt.Fprintf(d.Out, "Adopted: harness %s; undo with clicoder evolve --rollback %s%s\n", after, before, flags(o))
	project := filepath.Join(o.Root, ".clicoder", "harness", filepath.FromSlash(c.File))
	if _, err := os.Stat(project); o.Global && err == nil {
		fmt.Fprintf(d.Out, "warning: %s overrides the global %s in this project\n", project, c.File)
	}
	return nil
}

// Rollback restores the harness saved under hash, after saving the current one, so the
// rollback itself can be undone and no hand edit is lost.
func Rollback(o Options, hash string, out io.Writer) error {
	dir := targetLayer(o)
	if !hashName.MatchString(hash) {
		return fmt.Errorf("%q: %w", hash, ErrNoSnapshot)
	}
	if _, err := os.Stat(filepath.Join(dir, "history", hash)); err != nil {
		return fmt.Errorf("%s: %w", hash, ErrNoSnapshot)
	}
	current, err := Snapshot(dir)
	if err != nil {
		return err
	}
	if err := Restore(dir, hash); err != nil {
		return err
	}
	fmt.Fprintf(out, "Restored harness %s in %s; undo with clicoder evolve --rollback %s%s\n", hash, dir, current,
		flags(o))
	return nil
}

func targetLayer(o Options) string {
	if o.Global {
		return filepath.Join(o.Home, ".clicoder", "harness")
	}
	return filepath.Join(o.Root, ".clicoder", "harness")
}

// below is the home whose layers the target layer inherits from: the global layer is
// below the project's; only the embedded one is below the global layer.
func below(o Options) string {
	if o.Global {
		return ""
	}
	return o.Home
}

// flags repeats where the layer is, so a printed undo command works from any directory.
func flags(o Options) string {
	if o.Global {
		return " --global"
	}
	return ` --root "` + o.Root + `"`
}
