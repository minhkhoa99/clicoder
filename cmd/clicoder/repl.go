package main

import (
	"clicoder/internal/agent"
	"clicoder/internal/budget"
	"clicoder/internal/model"
	"clicoder/internal/ui"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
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
		res, err := r.turn(ctx, line)
		report(r.term.Out, res, err)
		if r.cfg.Quiet {
			quietWarn(r.term.Out, res)
		} else {
			fmt.Fprintln(r.term.Out, band(res, r.cfg.Model, r.agent.HarnessHash))
		}
	}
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
