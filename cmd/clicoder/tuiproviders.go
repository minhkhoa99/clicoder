package main

import (
	"clicoder/internal/config"
	"clicoder/internal/llm"
	"clicoder/internal/model"
	"clicoder/internal/tui"
	"cmp"
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"
)

// Fetch lists the models of the provider /connect is adding.
func (b *tuiBackend) Fetch(ctx context.Context, baseURL, keyEnv string) ([]string, error) {
	var key string
	if keyEnv != "" {
		key = os.Getenv(keyEnv)
	}
	return llm.OpenAI{BaseURL: baseURL, Key: key, HTTP: cmp.Or(b.http, http.DefaultClient)}.Models(ctx)
}

// Save adds the provider /connect asked for to config.json, and to the router at once. Not during a turn:
// its requests read the router's providers.
func (b *tuiBackend) Save(c tui.Connect) ([]model.ModelChoice, error) {
	if !b.mu.TryLock() {
		return nil, errBusy
	}
	defer b.mu.Unlock()
	var p config.Provider
	err := config.Save(b.cfg.Home, func(f *config.File) {
		p = f.Providers[c.Name]
		p.BaseURL, p.KeyEnv = c.URL, c.KeyEnv
		if !slices.Contains(p.Models, c.Model) {
			p.Models = append(p.Models, c.Model)
		}
		f.Providers[c.Name] = p
	})
	if err != nil {
		return nil, err
	}
	if b.extra == nil {
		b.extra = map[string]llm.Endpoint{}
	}
	b.extra[c.Name] = llm.Endpoint{URL: p.BaseURL, KeyEnv: p.KeyEnv, Models: p.Models}
	return llm.Choices(b.extra, os.Getenv), nil
}

// Use switches to model id: an open session ends, and the next turn starts one with id. The choice is saved
// as config.json's model and first recent one; a failed save still switches.
func (b *tuiBackend) Use(id string) error {
	if !b.mu.TryLock() {
		return errBusy
	}
	defer b.mu.Unlock()
	b.cfg.Model = id
	if b.a != nil {
		b.endSession()
	}
	err := config.Save(b.cfg.Home, func(f *config.File) {
		f.Model, f.Recent = id, model.PushRecent(f.Recent, id)
	})
	if err != nil {
		return fmt.Errorf("switched, but not saved for next time: %w", err)
	}
	return nil
}
