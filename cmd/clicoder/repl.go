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
		if r.git != nil {
			r.logGit()
			r.git = nil
		}
		res, err := r.turn(ctx, line)
		report(r.term.Out, res, err)
		if r.cfg.Quiet {
			quietWarn(r.term.Out, res)
		} else {
			fmt.Fprintln(r.term.Out, band(res, r.cfg.Model, r.agent.HarnessHash))
		}
	}
}

// logGit logs the session's code state, captured in the background since startup, so
// `clicoder evolve` can replay this session's first task on the same code.
func (r replState) logGit() {
	st, ok := <-r.git
	if !ok {
		return
	}
	ev := session.Event{Kind: session.KindGit, At: time.Now().UTC(), Git: &st}
	if err := errors.Join(r.agent.Log.Append(ev), r.agent.Log.Flush()); err != nil {
		fmt.Fprintln(r.term.Out, "warning: code state not logged: "+err.Error())
	}
}

// gitState reads root's code state in the background; the channel closes without a value
// when root is not a git repository or git fails.
func gitState(ctx context.Context, root string) <-chan model.GitState {
	ch := make(chan model.GitState, 1)
	go func() {
		defer close(ch)
		if st, err := tool.GitState(ctx, root); err == nil {
			ch <- st
		}
	}()
	return ch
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
	defer fmt.Fprintln(out)
	switch {
	case errors.Is(err, context.Canceled):
		fmt.Fprint(out, "\n[cancelled]")
	case err != nil:
		fmt.Fprintf(out, "\nerror: %v", err)
	case res.Stop == model.StopRefusal:
		fmt.Fprintf(out, "\n%s", res.Text)
	case res.Stop == model.StopMaxTokens:
		fmt.Fprint(out, "\n[stopped: max_tokens]")
	}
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
