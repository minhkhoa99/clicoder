package main

import (
	"clicoder/internal/agent"
	"clicoder/internal/budget"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"clicoder/internal/tool"
	"clicoder/internal/ui"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// loop reads lines and runs turns until EOF or Ctrl+C at the prompt.
func (r replState) loop(ctx context.Context) error {
	for {
		line, err := r.readLine(ctx)
		if errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) {
			return nil
		}
		if err != nil {
			return err
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		if r.needGit {
			if !r.logGit(ctx) {
				continue // Ctrl+C while reading it: back to the prompt
			}
			r.needGit = false
		}
		res, err := r.turn(ctx, line)
		r.show(res, err)
	}
}

// show prints how a turn ended, then the cost band (only warnings with --quiet).
func (r replState) show(res agent.TurnResult, err error) {
	report(r.term.Out, res, err)
	if r.cfg.Quiet {
		quietWarn(r.term.Out, res)
		return
	}
	fmt.Fprintln(r.term.Out, band(res, r.cfg.Model, r.agent.HarnessHash))
}

// logGit logs the code state the first task runs on, so `clicoder evolve` can replay it.
// It reads it now, not at launch, and returns false when Ctrl+C stopped it.
func (r replState) logGit(ctx context.Context) bool {
	gctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go r.cancelOnSignal(gctx, cancel)
	if !recordGit(gctx, r.cfg.Root, r.agent.Log, r.term.Out) {
		fmt.Fprintln(r.term.Out, "cancelled")
		return false
	}
	return true
}

// recordGit logs the code state of root to w; notes and warnings go to out. It returns false when ctx
// ended first.
func recordGit(ctx context.Context, root string, w *session.Writer, out io.Writer) bool {
	st, err := tool.GitState(ctx, root)
	switch {
	case ctx.Err() != nil:
		return false
	case errors.Is(err, tool.ErrNotTop):
		fmt.Fprintln(out, "note: code state not recorded, so clicoder evolve cannot replay this session: "+err.Error())
		return true
	case err != nil:
		return true // not a git repository: nothing to record
	}
	ev := session.Event{Kind: session.KindGit, At: time.Now().UTC(), Git: &st}
	if err := errors.Join(w.Append(ev), w.Flush()); err != nil {
		fmt.Fprintln(out, "warning: code state not logged: "+err.Error())
	}
	return true
}

// readLine returns context.Canceled when Ctrl+C arrives at the prompt.
func (r replState) readLine(ctx context.Context) (string, error) {
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go r.cancelOnSignal(rctx, cancel)
	return r.term.ReadLine(rctx)
}

// turn runs one agent turn; Ctrl+C cancels only this turn. Extra Ctrl+C pressed during
// the turn are dropped so they do not end the REPL at the next prompt.
func (r replState) turn(ctx context.Context, line string) (agent.TurnResult, error) {
	tctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go r.cancelOnSignal(tctx, cancel)
	res, err := r.agent.Turn(tctx, line)
	for len(r.sig) > 0 {
		<-r.sig
	}
	return res, err
}

func (r replState) cancelOnSignal(ctx context.Context, cancel context.CancelFunc) {
	select {
	case <-r.sig:
		cancel()
	case <-ctx.Done():
	}
}

// report ends the streamed answer's line and adds why the turn stopped, if unusual.
func report(out io.Writer, res agent.TurnResult, err error) {
	if note, _ := endNote(res, err); note != "" {
		fmt.Fprint(out, "\n"+note)
	}
	fmt.Fprintln(out)
}

// endNote is why a turn stopped, when that is worth a line, and whether it is an error.
func endNote(res agent.TurnResult, err error) (string, bool) {
	switch {
	case errors.Is(err, context.Canceled):
		return "[cancelled]", false
	case err != nil:
		return "error: " + err.Error(), true
	case res.Stop == model.StopRefusal:
		return res.Text, false
	case res.Stop == model.StopMaxTokens:
		return "[stopped: max_tokens]", false
	}
	return "", false
}

func band(res agent.TurnResult, modelID, harnessHash string) string {
	return ui.Band(ui.BandData{
		Cost: budget.Cost(res.Usage, budget.Prices[modelID]) + res.SubCost, CacheRatio: budget.CacheRatio(res.Usage),
		Usage: res.Usage, Tools: res.Tools, Harness: harnessHash, Warn: res.Warn, Test: res.Test,
	})
}

// quietWarn prints a turn's warning when --quiet hides the band that carries it.
func quietWarn(out io.Writer, res agent.TurnResult) {
	if res.Warn != "" {
		fmt.Fprintln(out, "warning: "+res.Warn)
	}
}
