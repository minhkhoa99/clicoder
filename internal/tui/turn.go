package tui

import (
	"clicoder/internal/model"
	"context"
	"fmt"
	"time"
)

const (
	textPaintEvery = 16 * time.Millisecond // streamed text repaints at most this often
	quitWait       = 2 * time.Second       // quitting waits this long for a running turn to stop
)

// runEffects carries out an Update's effects on the Backend.
func (l *loop) runEffects(ctx context.Context, ef Effect, mode model.PermMode) {
	if ef.Reply {
		l.answer(ef.Approval)
	}
	if ef.Cancel && l.cancel != nil {
		l.cancel()
	}
	if ef.Reset && l.backend != nil {
		l.backend.Reset()
	}
	if ef.Turn != "" || ef.Compact || ef.Shell != "" || ef.Undo {
		l.startTurn(ctx, ef, mode)
	}
}

// startTurn runs a turn or a compaction on the Backend in a goroutine. Its events reach the loop on
// l.agent; the last one is AgentEnd.
func (l *loop) startTurn(ctx context.Context, ef Effect, mode model.PermMode) {
	if l.backend == nil || l.cancel != nil {
		return
	}
	tctx, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	emit := func(ev AgentEvent) {
		select {
		case l.agent <- ev:
		case <-tctx.Done(): // stopped: the loop may no longer read
		}
	}
	go func() {
		end := TurnEnd{}
		defer func() {
			if r := recover(); r != nil { // keep the UI, and the terminal, alive
				end = TurnEnd{Note: fmt.Sprint("error: ", r), Err: true}
			}
			l.agent <- AgentEvent{Kind: AgentEnd, End: end}
		}()
		switch {
		case ef.Compact:
			end = l.backend.Compact(tctx, emit)
			return
		case ef.Shell != "":
			end = l.backend.Shell(tctx, ef.Shell, emit)
			return
		case ef.Undo:
			end = l.backend.Undo(tctx, ef.Force, emit)
			return
		}
		end = l.backend.Turn(tctx, ef.Turn, mode, emit)
	}()
}

// onAgent applies one event of the running turn and reports whether it needs a paint now; streamed text
// is painted by textTick instead.
func (l *loop) onAgent(s State, ev AgentEvent) (State, bool) {
	switch ev.Kind {
	case AgentAsk:
		l.reply = ev.Reply
	case AgentEnd:
		l.cancel()
		l.cancel, l.reply = nil, nil
	}
	return OnAgent(s, ev, l.clock()), ev.Kind != AgentText
}

// textTick is when streamed text is next painted: at once when the last paint is old enough, else at most
// textPaintEvery after it. A pending tick is kept.
func (l *loop) textTick(pending <-chan time.Time) <-chan time.Time {
	if pending != nil {
		return pending
	}
	return time.After(max(textPaintEvery-time.Since(l.painted), 0))
}

// answer sends the user's yes or no to the pending ask. The channel is buffered: this never blocks.
func (l *loop) answer(allow model.Approval) {
	if l.reply == nil {
		return
	}
	select {
	case l.reply <- allow:
	default:
	}
	l.reply = nil
}

// finish stops a running turn and waits, at most quitWait, for it to end, so its last log lines are written.
func (l *loop) finish() {
	if l.cancel == nil {
		return
	}
	l.answer(model.Approval{})
	l.cancel()
	deadline := time.After(quitWait)
	for {
		select {
		case ev := <-l.agent:
			if ev.Kind == AgentEnd {
				return
			}
		case <-deadline:
			return
		}
	}
}
