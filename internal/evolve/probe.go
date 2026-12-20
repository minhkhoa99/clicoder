package evolve

import (
	"clicoder/internal/session"
	"clicoder/internal/tool"
	"context"
	"encoding/json"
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
		err := errors.Join(r.remove(context.WithoutCancel(ctx), r.o.Root, wt), os.RemoveAll(tmp))
		if err != nil {
			fmt.Fprintf(r.d.Out, "warning: probe worktree %s not fully removed: %v\n", wt, err)
		}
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
	return ApplyOver(layer, c, r.lessons)
}

// keepLog copies a probe's log and its subagents' logs to .clicoder/evolve/<run>/:
// <n>.jsonl and <n>-<child>.jsonl. The worktree that holds them is removed next.
func (r *probeRun) keepLog(n int, logPath string) error {
	dir, err := r.runDir()
	if err != nil {
		return err
	}
	if err := copyFile(logPath, filepath.Join(dir, fmt.Sprintf("%d.jsonl", n))); err != nil {
		return err
	}
	evs, err := session.Read(logPath)
	for _, e := range evs {
		if e.Kind != session.KindSubagent || e.Link == nil || e.Link.ID != filepath.Base(e.Link.ID) {
			continue
		}
		child := filepath.Join(filepath.Dir(logPath), e.Link.ID+".jsonl")
		err = errors.Join(err, copyFile(child, filepath.Join(dir, fmt.Sprintf("%d-%s.jsonl", n, e.Link.ID))))
	}
	return err
}

// runDir is .clicoder/evolve/<run>, made on first use; git ignores everything under evolve/.
func (r *probeRun) runDir() (string, error) {
	base := filepath.Join(r.o.Root, ".clicoder", "evolve")
	dir := filepath.Join(base, r.runID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, os.WriteFile(filepath.Join(base, ".gitignore"), []byte("*\n"), 0o644)
}

// logReflect writes the reflect request and reply: what the model saw is logged.
func (r *probeRun) logReflect(rec *recorder) error {
	dir, err := r.runDir()
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(reflectLog{Request: rec.req, Reply: rec.resp}, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "reflect.json"), b, 0o644)
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

func cmpErr(err, fallback error) error {
	if err != nil {
		return err
	}
	return fallback
}
