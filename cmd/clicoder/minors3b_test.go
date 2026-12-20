package main

import (
	"clicoder/internal/tui"
	"errors"
	"testing"
)

// Use without a known home switches but cannot save: the UI keeps the new model.
func TestUseNotSavedIsMarked(t *testing.T) {
	b, _ := newBackend(t, &fakeProvider{})
	b.cfg.Home = ""
	if err := b.Use("p/x"); !errors.Is(err, tui.ErrNotSaved) || b.cfg.Model != "p/x" {
		t.Fatal(err, b.cfg.Model)
	}
}
