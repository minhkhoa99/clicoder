package tui

import (
	"clicoder/internal/model"
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeProviders records what the UI asks of it.
type fakeProviders struct {
	mu      sync.Mutex
	used    []string
	saved   []Connect
	release chan struct{} // Fetch waits for it when set
	entered chan struct{} // closed when Fetch is called
	list    []string
}

func (p *fakeProviders) Fetch(context.Context, string, string) ([]string, error) {
	close(p.entered)
	if p.release != nil {
		<-p.release
	}
	return p.list, nil
}

func (p *fakeProviders) Save(c Connect) ([]model.ModelChoice, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.saved = append(p.saved, c)
	return []model.ModelChoice{{ID: c.Name + "/" + c.Model, Provider: c.Name}}, nil
}

func (p *fakeProviders) Use(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.used = append(p.used, id)
	return nil
}

func (p *fakeProviders) calls() ([]string, []Connect) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.used...), append([]Connect(nil), p.saved...)
}

func runProviders(c *fakeConsole, p Providers, o Options) <-chan error {
	done := make(chan error, 1)
	o.Getenv, o.Providers, o.settle = noEnv, p, time.Millisecond
	o.Backend = &fakeBackend{turn: func(context.Context, string, func(AgentEvent)) TurnEnd { return TurnEnd{} }}
	go func() { done <- run(context.Background(), c, o, time.Now) }()
	return done
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatal("timed out")
}

func TestRunUseModel(t *testing.T) {
	p := &fakeProviders{}
	c := newFake()
	done := runProviders(c, p, Options{Model: "a", Models: []model.ModelChoice{{ID: "a"}, {ID: "p/x", Provider: "p"}}})
	say(c, "/models")
	waitOut(t, c, "p/x")
	c.send(key(KeyDown, 0), key(KeyEnter, 0))
	waitFor(t, func() bool { u, _ := p.calls(); return len(u) == 1 && u[0] == "p/x" })
	quitRun(t, c, done)
}

func TestRunConnectSaves(t *testing.T) {
	p := &fakeProviders{list: []string{"model-zeta"}, entered: make(chan struct{})}
	c := newFake()
	done := runProviders(c, p, Options{Model: "a"})
	say(c, "/connect")
	say(c, "or")
	say(c, "http://h/v1")
	c.send(key(KeyEnter, 0)) // the prefilled OR_API_KEY
	waitOut(t, c, "model-zeta")
	c.send(key(KeyEnter, 0))
	want := Connect{Step: 4, Name: "or", URL: "http://h/v1", KeyEnv: "OR_API_KEY", Model: "model-zeta"}
	waitFor(t, func() bool { _, s := p.calls(); return len(s) == 1 && s[0] == want })
	quitRun(t, c, done)
}

func TestFetchLateAfterCancel(t *testing.T) {
	p := &fakeProviders{list: []string{"late-model"}, release: make(chan struct{}), entered: make(chan struct{})}
	c := newFake()
	done := runProviders(c, p, Options{Model: "a"})
	say(c, "/connect")
	say(c, "or")
	say(c, "http://h/v1")
	c.send(key(KeyEnter, 0))
	<-p.entered
	c.send(key(KeyEsc, 0))
	time.Sleep(100 * time.Millisecond) // the loop takes the Esc before the list
	close(p.release)
	time.Sleep(50 * time.Millisecond)
	c.send(typeEvents("z")...) // a paint after the late answer
	waitOut(t, c, "z")
	if strings.Contains(c.output(), "late-model") {
		t.Fatal("the late list was shown")
	}
	c.send(ctrlCEv) // clears the "z"
	quitRun(t, c, done)
}
