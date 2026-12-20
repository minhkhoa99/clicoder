package main

import (
	"clicoder/internal/config"
	"clicoder/internal/llm"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"clicoder/internal/tui"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
)

func startModels(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	for _, f := range sessionFiles(t, root) {
		evs, err := session.Read(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range evs {
			if e.Kind == session.KindStart && e.Start != nil {
				out = append(out, e.Start.Model)
			}
		}
	}
	return out
}

func TestUseWritesConfig(t *testing.T) {
	b, root := newBackend(t, &fakeProvider{resps: []model.Response{answer("a"), answer("b")}})
	var e events
	b.Turn(context.Background(), "q", model.PermAsk, e.emit)
	if err := b.Use("p/x"); err != nil {
		t.Fatal(err)
	}
	f, err := config.ReadFile(b.cfg.Home)
	if err != nil || f.Model != "p/x" || !slices.Equal(f.Recent, []string{"p/x"}) {
		t.Fatal(f, err)
	}
	b.Turn(context.Background(), "q2", model.PermAsk, e.emit)
	if got := startModels(t, root); len(got) != 2 || !slices.Contains(got, "p/x") {
		t.Fatal("a new session starts with the new model:", got)
	}
}

func TestSaveProvider(t *testing.T) {
	b, _ := newBackend(t, &fakeProvider{})
	b.extra = map[string]llm.Endpoint{}
	t.Setenv("OR_KEY", "secret-value-9f3")
	got, err := b.Save(tui.Connect{Name: "or", URL: "http://h/v1", KeyEnv: "OR_KEY", Model: "m"})
	if err != nil || !slices.Contains(got, model.ModelChoice{ID: "or/m", Provider: "or"}) {
		t.Fatal(got, err)
	}
	if _, err = b.Save(tui.Connect{Name: "or", URL: "http://h/v1", KeyEnv: "OR_KEY", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	f, _ := config.ReadFile(b.cfg.Home)
	p := f.Providers["or"]
	if p.BaseURL != "http://h/v1" || p.KeyEnv != "OR_KEY" || !slices.Equal(p.Models, []string{"m"}) {
		t.Fatalf("%+v", f.Providers)
	}
	if b.extra["or"].URL != "http://h/v1" {
		t.Fatal("the router does not see the new provider")
	}
	raw, _ := os.ReadFile(config.FilePath(b.cfg.Home))
	if strings.Contains(string(raw), "secret-value-9f3") {
		t.Fatal("the key went into config.json")
	}
}

func TestFetchModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"m2"},{"id":"m1"}]}`))
	}))
	t.Cleanup(srv.Close)
	b, _ := newBackend(t, &fakeProvider{})
	if got, err := b.Fetch(context.Background(), srv.URL, ""); err != nil || !slices.Equal(got, []string{"m1", "m2"}) {
		t.Fatal(got, err)
	}
}

func TestUseWhileTurnRuns(t *testing.T) {
	g := &gateProvider{entered: make(chan struct{}), release: make(chan struct{})}
	b := &tuiBackend{cfg: testConfig(t), p: g, extra: map[string]llm.Endpoint{}}
	done := make(chan struct{})
	go func() {
		b.Turn(context.Background(), "q", model.PermAsk, func(tui.AgentEvent) {})
		close(done)
	}()
	<-g.entered
	if err := b.Use("p/x"); !errors.Is(err, errBusy) {
		t.Fatal(err)
	}
	if _, err := b.Save(tui.Connect{Name: "or", URL: "http://h", Model: "m"}); !errors.Is(err, errBusy) {
		t.Fatal(err)
	}
	close(g.release)
	<-done
	if err := b.close(); err != nil {
		t.Fatal(err)
	}
}
