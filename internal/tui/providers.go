package tui

import (
	"context"
	"slices"
	"time"
)

const fetchWait = 10 * time.Second // how long /connect waits for a provider's model list

// providerEffects carries out what /models and /connect asked for. Save and Use touch only local files, so
// they run here; the model list comes over the network and arrives later as an AgentModels event.
func (l *loop) providerEffects(ctx context.Context, s State, ef Effect) State {
	if ef.Use == "" && ef.Fetch == nil && ef.Save == nil {
		return s
	}
	if l.providers == nil {
		s.Notice = "providers are not available in this run"
		return s
	}
	switch {
	case ef.Use != "":
		if err := l.providers.Use(ef.Use); err != nil {
			s.Log = append(slices.Clip(s.Log), Entry{Kind: EntryErr, Text: "model " + ef.Use + ": " + err.Error()})
		}
	case ef.Fetch != nil:
		l.fetch(ctx, *ef.Fetch)
	case ef.Save != nil:
		ms, err := l.providers.Save(*ef.Save)
		ev := AgentEvent{Kind: AgentSaved, Models: ms}
		if err != nil {
			ev.Text = err.Error()
		}
		s = OnAgent(s, ev, l.clock())
	}
	return s
}

// fetch asks for the provider's models in a goroutine; the answer reaches the loop on l.agent.
func (l *loop) fetch(ctx context.Context, c Connect) {
	go func() {
		fctx, cancel := context.WithTimeout(ctx, fetchWait)
		defer cancel()
		list, err := l.providers.Fetch(fctx, c.URL, c.KeyEnv)
		ev := AgentEvent{Kind: AgentModels, List: list, URL: c.URL}
		if err != nil {
			ev.Text = err.Error()
		}
		select {
		case l.agent <- ev:
		case <-ctx.Done():
		}
	}()
}
