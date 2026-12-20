package tui

import (
	"clicoder/internal/model"
	"slices"
	"strings"
	"testing"
)

func withModels(s State) State {
	s.Model, s.Provider = "a", "Anthropic"
	s.Models = []model.ModelChoice{
		{ID: "a", Provider: "Anthropic"}, {ID: "p/x", Provider: "p"}, {ID: "p/y", Provider: "p"},
	}
	return s
}

func TestModelItemsOrder(t *testing.T) {
	s := withModels(st())
	s.Recent = []string{"p/y"}
	if got := names(modelItems(s)); !slices.Equal(got, []string{"p/y", "a", "p/x"}) {
		t.Fatal(got)
	}
}

func TestModelItemsCurrentUnknown(t *testing.T) {
	s := withModels(st())
	s.Model = "zz"
	if got := names(modelItems(s)); got[0] != "zz" || len(got) != 4 {
		t.Fatal(got)
	}
}

func TestModelsNoKeyDim(t *testing.T) {
	s := withModels(st())
	s.Models = append(s.Models, model.ModelChoice{ID: "or/m", Provider: "or", NoKey: "OR_KEY"})
	it := modelItems(s)[3]
	if it.Kind != ItemNoKey || it.Desc != "(no key: OR_KEY)" {
		t.Fatalf("%+v", it)
	}
	s, ef := pickModel(s, it)
	if s.Model != "a" || ef.Use != "" || !strings.Contains(s.Notice, "OR_KEY") {
		t.Fatal(s.Model, ef, s.Notice)
	}
}

func TestModelsSwitchInPlace(t *testing.T) {
	s, _ := enter(withModels(st()), "/models")
	if s.Pop.Kind != PopModels || s.Pop.Items[s.Pop.Sel].Name != "a" {
		t.Fatalf("%+v", s.Pop)
	}
	s, _ = press(s, KeyDown, 0)
	s, ef := press(s, KeyEnter, 0)
	if s.Model != "p/x" || s.Provider != "p" || ef.Use != "p/x" || s.Recent[0] != "p/x" || s.Pop.Kind != PopNone {
		t.Fatal(s.Model, s.Provider, ef, s.Recent)
	}
}

func TestModelsSwitchNewSession(t *testing.T) {
	s := withModels(st())
	s.Log = []Entry{{Kind: EntryUser, Text: "hi"}}
	s, ef := pickModel(s, Item{Name: "p/x", Desc: "p", Kind: ItemModel})
	if s.Log != nil || s.Notice != "new session with p/x" || ef.Use != "p/x" {
		t.Fatal(s.Log, s.Notice, ef)
	}
	if _, ef = pickModel(s, Item{Name: "p/x", Kind: ItemModel}); ef.Use != "" {
		t.Fatal("the same model again changes nothing")
	}
}

func TestModelsFilter(t *testing.T) {
	s, _ := enter(withModels(st()), "/models")
	s, _ = typeIn(s, "px")
	if got := names(s.Pop.Items); !slices.Equal(got, []string{"p/x"}) || s.Pop.Kind != PopModels {
		t.Fatal(got)
	}
}

func TestModelsBusy(t *testing.T) {
	s := withModels(st())
	s.Busy = true
	if s, _ = enter(s, "/models"); s.Pop.Kind != PopNone || s.Notice != busyNotice {
		t.Fatal(s.Pop.Kind, s.Notice)
	}
}

func TestModelsView(t *testing.T) {
	s, _ := enter(withModels(st()), "/models")
	if out := View(s, t0).String(); !strings.Contains(out, "p/x  p") || !strings.Contains(out, ">\n") {
		t.Fatal(out)
	}
}
