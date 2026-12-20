package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestConnectIgnoresPalette(t *testing.T) {
	s, _ := enter(stAI(), "/connect")
	if s, _ = press(s, KeyRune, ModCtrl); s.Pop.Kind != PopNone {
		t.Fatal(s.Pop.Kind)
	}
	if s, _ = Update(s, Event{Key: KeyRune, Rune: 'p', Mod: ModCtrl}, t0); s.Pop.Kind != PopNone || s.Connect == nil {
		t.Fatal("Ctrl+P opened the palette over /connect")
	}
}

func TestKeyEnvRefusesKeyLikeNames(t *testing.T) {
	for _, v := range []string{"AKIAIOSFODNN7EXAMPLE", strings.Repeat("A_", 40)} {
		if ok, _ := validKeyEnv(v); ok {
			t.Errorf("%q accepted", v)
		}
	}
	for _, v := range []string{"OPENROUTER_API_KEY", "MYPROVIDERKEY", "GEMINI_API_KEY_2"} {
		if ok, _ := validKeyEnv(v); !ok {
			t.Errorf("%q refused", v)
		}
	}
}

func TestConnectModelIDOneWord(t *testing.T) {
	s, _ := toModelStep(t)
	s.Input = setInput(s.Input, "a b")
	if s, ef := press(s, KeyEnter, 0); ef.Save != nil || s.Notice != "model id: no spaces or control characters" {
		t.Fatal(ef.Save, s.Notice)
	}
}

func TestConnectFailedSaveKeepsChoice(t *testing.T) {
	s, _ := toModelStep(t)
	s = OnAgent(s, AgentEvent{Kind: AgentModels, URL: orURL, List: []string{"a", "b"}}, t0)
	s, _ = press(s, KeyDown, 0)
	s, ef := press(s, KeyEnter, 0)
	if ef.Save == nil || ef.Save.Model != "b" {
		t.Fatalf("%+v", ef.Save)
	}
	s = OnAgent(s, AgentEvent{Kind: AgentSaved, Text: "disk full"}, t0)
	if s.Pop.Kind != PopModels || s.Pop.Items[s.Pop.Sel].Name != "b" {
		t.Fatalf("%+v", s.Pop)
	}
	s = OnAgent(s, AgentEvent{Kind: AgentSaved}, t0)
	if s.Pop.Kind != PopNone || s.Connect != nil {
		t.Fatal("a saved provider closes the dialog")
	}
}

func TestPickModelCarriesPrevious(t *testing.T) {
	s, ef := pickModel(withModels(st()), Item{Name: "p/x", Desc: "p", Kind: ItemModel})
	if ef.Use != "p/x" || ef.Was != [2]string{"a", "Anthropic"} || s.Model != "p/x" {
		t.Fatal(ef)
	}
}

// failUse fails every Use with err.
type failUse struct {
	fakeProviders
	err error
}

func (f *failUse) Use(string) error { return f.err }

func TestUseErrorRestoresModel(t *testing.T) {
	s := withModels(st())
	l := &loop{providers: &failUse{err: errors.New("busy")}, clock: time.Now}
	s2, ef := pickModel(s, Item{Name: "p/x", Desc: "p", Kind: ItemModel})
	if s2 = l.providerEffects(context.Background(), s2, ef); s2.Model != "a" || s2.Provider != "Anthropic" {
		t.Fatal("a refused switch keeps the old model:", s2.Model)
	}
	l.providers = &failUse{err: errors.Join(ErrNotSaved, errors.New("disk"))}
	s2, ef = pickModel(s, Item{Name: "p/x", Desc: "p", Kind: ItemModel})
	if s2 = l.providerEffects(context.Background(), s2, ef); s2.Model != "p/x" {
		t.Fatal("switched but not saved keeps the new model")
	}
}

// ctxProviders reports when a Fetch's context ends.
type ctxProviders struct {
	fakeProviders
	stopped chan struct{}
}

func (p *ctxProviders) Fetch(ctx context.Context, _, _ string) ([]string, error) {
	<-ctx.Done()
	close(p.stopped)
	return nil, ctx.Err()
}

func TestEscStopsFetch(t *testing.T) {
	p := &ctxProviders{stopped: make(chan struct{})}
	c := newFake()
	done := runProviders(c, p, Options{Model: "a"})
	say(c, "/connect")
	say(c, "or")
	say(c, "http://h/v1")
	c.send(key(KeyEnter, 0))
	time.Sleep(100 * time.Millisecond)
	c.send(key(KeyEsc, 0))
	select {
	case <-p.stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("Esc did not stop the model list request")
	}
	quitRun(t, c, done)
}
