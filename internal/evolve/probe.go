package evolve

import (
	"clicoder/internal/session"
	"clicoder/internal/tool"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// probeAll runs every candidate, splitting what is left of the budget evenly among the
// probes still to run, so one probe's overshoot is taken from the next.
func (r *probeRun) probeAll(ctx context.Context, cs []Candidate) ([]Outcome, error) {
	outs := make([]Outcome, 0, len(cs))
	for i, c := range cs {
		fmt.Fprintf(r.d.Out, "probe %d/%d: %s — %s\n", i+1, len(cs), c.File, c.Reason)
		cp := &capProvider{inner: r.d.Provider, left: r.pool / (len(cs) - i)}
		start := cp.left
		out := r.probeOne(ctx, i+1, c, cp)
		r.pool -= start - cp.left
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		outs = append(outs, out)
	}
	return outs, nil
}

// probeOne replays the baseline task with c applied, in a worktree it always removes.
func (r *probeRun) probeOne(ctx context.Context, n int, c Candidate, cp *capProvider) Outcome {
	out := Outcome{Candidate: c}
	tmp, err := os.MkdirTemp("", "clicoder-probe-")
	if err != nil {
		out.Err = err
		return out
	}
	wt := filepath.Join(tmp, "wt")
	defer func() {
		_ = tool.WorktreeRemove(context.WithoutCancel(ctx), r.o.Root, wt) // best effort: the dir goes next
		_ = os.RemoveAll(tmp)
	}()
	if out.Err = r.prepare(ctx, wt, c); out.Err != nil {
		return out
	}
	ps := ProbeSpec{
		Root: wt, MainRoot: r.o.Root, Task: r.base.Task, Model: r.base.Model, Effort: r.base.Effort,
		Provider: cp,
	}
	logPath, err := r.d.Probe(ctx, ps)
	if logPath == "" {
		out.Err = cmpErr(err, errors.New("probe wrote no session log"))
		return out
	}
	evs, rerr := session.Read(logPath)
	_, st, ok := FirstTurn(evs)
	if !ok {
		out.Err = cmpErr(errors.Join(err, rerr), errors.New("probe did not finish its turn"))
		return out
	}
	out.Stats = st
	if err := r.keepLog(n, logPath); err != nil {
		fmt.Fprintln(r.d.Out, "warning: probe log not kept: "+err.Error())
	}
	return out
}

// prepare checks out the session's code with its uncommitted diff, then the user's
// current project harness with c applied.
func (r *probeRun) prepare(ctx context.Context, wt string, c Candidate) error {
	if err := tool.WorktreeAdd(ctx, r.o.Root, wt, r.base.Git.Head); err != nil {
		return err
	}
	if err := tool.ApplyPatch(ctx, wt, r.base.Git.Patch); err != nil {
		return err
	}
	layer := filepath.Join(wt, ".clicoder", "harness")
	if err := os.RemoveAll(layer); err != nil { // committed harness files give way to the current ones
		return err
	}
	if err := CopyLayer(filepath.Join(r.o.Root, ".clicoder", "harness"), layer); err != nil {
		return err
	}
	return Apply(layer, c)
}

// keepLog copies a probe's log to .clicoder/evolve/<run>/<n>.jsonl, which git ignores.
func (r *probeRun) keepLog(n int, logPath string) error {
	dir := filepath.Join(r.o.Root, ".clicoder", "evolve")
	if err := os.MkdirAll(filepath.Join(dir, r.runID), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*\n"), 0o644); err != nil {
		return err
	}
	b, err := os.ReadFile(logPath)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, r.runID, fmt.Sprintf("%d.jsonl", n)), b, 0o644)
}

func cmpErr(err, fallback error) error {
	if err != nil {
		return err
	}
	return fallback
}
