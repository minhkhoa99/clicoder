package main

import (
	"clicoder/internal/agent"
	"clicoder/internal/budget"
	"clicoder/internal/config"
	"clicoder/internal/harness"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"clicoder/internal/tool"
	"clicoder/internal/ui"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

// run wires one session and drives the REPL until EOF or Ctrl+C at the prompt.
func run(ctx context.Context, cfg config.Config, pr *ui.Prompter, p agent.Provider) error {
	h := harness.Load()
	w, hist, err := openSession(cfg, h.Hash)
	if err != nil {
		return err
	}
	s := tool.NewSet(cfg.Root)
	a := &agent.Agent{
		Cfg: agent.Config{
			Model: cfg.Model, Effort: cfg.Effort, Allow: cfg.Allow, Deny: cfg.Deny, Yes: cfg.Yes,
		},
		Provider: p, Tools: []agent.Tool{s.Read, s.Grep, s.Edit, s.Shell},
		Approver: pr, Sink: ui.Printer{Out: pr.Out}, Log: w, Harness: h, History: hist,
	}
	return errors.Join(repl(ctx, a, pr, cfg), w.Close())
}

// openSession starts a new log, or reopens --resume's log and rebuilds history from it.
func openSession(cfg config.Config, harnessHash string) (*session.Writer, []model.Message, error) {
	dir := filepath.Join(cfg.Root, ".clicoder", "sessions")
	id, hist, logged := cfg.Resume, []model.Message(nil), 0
	if id == "" {
		id = session.NewID()
	} else {
		if id != filepath.Base(id) || strings.ContainsAny(id, `/\`) {
			return nil, nil, fmt.Errorf("resume %q: %w", id, errBadSessionID)
		}
		evs, err := session.Read(filepath.Join(dir, id+".jsonl"))
		if err != nil {
			return nil, nil, fmt.Errorf("resume %s: %w", id, err)
		}
		hist, logged = session.Derive(evs), countMessages(evs)
	}
	w, err := session.Open(dir, id)
	if err != nil {
		return nil, nil, err
	}
	start := session.Start{Model: cfg.Model, Effort: cfg.Effort, HarnessHash: harnessHash, Cwd: cfg.Root}
	err = w.Append(session.Event{Kind: session.KindStart, At: time.Now().UTC(), Start: &start})
	if err == nil && len(hist) > logged {
		// Derive synthesized results for an unanswered tool_use: log them before sending.
		err = w.Append(session.Event{Kind: session.KindToolResults, At: time.Now().UTC(), Msg: &hist[len(hist)-1]})
	}
	if err = errors.Join(err, w.Flush()); err != nil {
		return nil, nil, errors.Join(err, w.Close())
	}
	return w, hist, nil
}

func countMessages(evs []session.Event) int {
	n := 0
	for _, e := range evs {
		if e.Msg != nil && (e.Kind == session.KindUser || e.Kind == session.KindAssistant ||
			e.Kind == session.KindToolResults) {
			n++
		}
	}
	return n
}

func repl(ctx context.Context, a *agent.Agent, pr *ui.Prompter, cfg config.Config) error {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)
	for {
		line, err := readLine(ctx, pr, sig)
		if errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) {
			return nil
		}
		if err != nil {
			return err
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		res, err := turn(ctx, a, line, sig)
		report(pr.Out, res, err)
		if !cfg.Quiet {
			fmt.Fprintln(pr.Out, band(res, cfg.Model, a.Harness.Hash))
		}
	}
}

// readLine returns io.EOF-like context.Canceled when Ctrl+C arrives at the prompt.
func readLine(ctx context.Context, pr *ui.Prompter, sig <-chan os.Signal) (string, error) {
	ch := make(chan lineResult, 1)
	go func() {
		s, err := pr.ReadLine()
		ch <- lineResult{s, err}
	}()
	select {
	case r := <-ch:
		return r.line, r.err
	case <-sig:
		return "", context.Canceled
	case <-ctx.Done():
		return "", context.Canceled
	}
}

// turn runs one agent turn; Ctrl+C cancels only this turn.
func turn(ctx context.Context, a *agent.Agent, line string, sig <-chan os.Signal) (agent.TurnResult, error) {
	tctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-sig:
			cancel()
		case <-tctx.Done():
		}
	}()
	return a.Turn(tctx, line)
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
		Cost: budget.Cost(res.Usage, budget.Prices[modelID]), CacheRatio: budget.CacheRatio(res.Usage),
		Usage: res.Usage, Tools: res.Tools, Harness: harnessHash,
	})
}
