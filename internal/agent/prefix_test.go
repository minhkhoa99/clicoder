package agent

import (
	"clicoder/internal/model"
	"context"
	"errors"
	"reflect"
	"testing"
)

func systemTexts(h []model.Message) (texts []string, follows bool) {
	follows = true
	for i, m := range h {
		if m.Role == model.RoleSystem {
			texts = append(texts, m.Blocks[0].Text)
			follows = follows && i > 0 && h[i-1].Role == model.RoleUser
		}
	}
	return texts, follows
}

func TestEnvSentOnceWhileUnchanged(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{text("1"), text("2"), text("3")}}
	a, _ := newAgent(t, p)
	envs := []string{"E", "E", "F"}
	for i := range envs {
		a.Env = func() string { return envs[i] }
		if _, err := a.Turn(context.Background(), "q"); err != nil {
			t.Fatal(err)
		}
	}
	texts, follows := systemTexts(a.History)
	if !reflect.DeepEqual(texts, []string{"E", "F"}) || !follows {
		t.Fatalf("system messages %q, each after a user message: %v", texts, follows)
	}
	if last := p.reqs[0].Messages; last[len(last)-1].Role != model.RoleSystem {
		t.Fatal("env message is not the last message of the first request")
	}
}

func TestRequestUsesPinnedPrefix(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{text("ok")}}
	a, _ := newAgent(t, p, fakeTool{name: "x"})
	pinned := model.Prefix{
		System: []string{"s1", "s2"}, StaticCount: 1,
		Tools: []model.ToolSpec{{Name: "x", Description: "logged", Schema: []byte(`{}`)}},
	}
	a.Prefix = pinned
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	r := p.reqs[0]
	got := model.Prefix{System: r.System, StaticCount: r.StaticCount, Tools: r.Tools}
	if !reflect.DeepEqual(got, pinned) {
		t.Fatalf("request prefix %+v, want %+v", got, pinned)
	}
}

func TestTaskBudgetInRequest(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{text("ok")}}
	a, _ := newAgent(t, p)
	a.Cfg.TaskBudget = 30000
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	if p.reqs[0].TaskBudget != 30000 {
		t.Fatalf("TaskBudget = %d", p.reqs[0].TaskBudget)
	}
}

func TestSelect(t *testing.T) {
	all := []Tool{fakeTool{name: "read"}, fakeTool{name: "shell"}}
	got, err := Select(all, []string{"shell", "read"})
	if err != nil || len(got) != 2 || got[0].Spec().Name != "shell" || got[1].Spec().Name != "read" {
		t.Fatalf("Select = %v, %v", got, err)
	}
	if _, err := Select(all, []string{"nope"}); !errors.Is(err, ErrUnknownTool) {
		t.Fatalf("err = %v", err)
	}
}

func TestPrefixChangeWarns(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{text("1"), text("2"), text("3")}}
	a, _ := newAgent(t, p)
	for i, want := range []string{"", "", "cache prefix changed"} {
		if i == 2 {
			a.Prefix.System = []string{"changed"}
		}
		res, err := a.Turn(context.Background(), "q")
		if err != nil || res.Warn != want {
			t.Fatalf("turn %d: Warn %q, err %v; want %q", i, res.Warn, err, want)
		}
	}
}

func TestUsedTracksLastRequest(t *testing.T) {
	r := text("ok")
	r.Usage = model.Usage{Input: 3, CacheRead: 40, CacheWrite: 7, Output: 9}
	a, _ := newAgent(t, &fakeProvider{resps: []model.Response{r}})
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	if a.Used != 50 {
		t.Fatalf("Used = %d, want 50", a.Used)
	}
}
