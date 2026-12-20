package main

import (
	"bufio"
	"bytes"
	"clicoder/internal/config"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"clicoder/internal/ui"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeProvider answers every request with a fixed response and records requests.
type fakeProvider struct {
	resps []model.Response
	reqs  []model.Request
}

func (f *fakeProvider) Stream(_ context.Context, r model.Request, onText func(string)) (model.Response, error) {
	r.Messages = slices.Clone(r.Messages)
	f.reqs = append(f.reqs, r)
	resp := f.resps[0]
	if len(f.resps) > 1 {
		f.resps = f.resps[1:]
	}
	for _, b := range resp.Message.Blocks {
		if b.Kind == model.BlockText {
			onText(b.Text)
		}
	}
	return resp, nil
}

func answer(s string) model.Response {
	return model.Response{
		Stop: model.StopEndTurn, Usage: model.Usage{Input: 10, Output: 2},
		Message: model.Message{Role: model.RoleAssistant, Blocks: []model.Block{{Kind: model.BlockText, Text: s}}},
	}
}

func testConfig(t *testing.T) config.Config {
	t.Helper()
	return testConfigAt(t, t.TempDir())
}

func onlySession(t *testing.T, root string) string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(root, ".clicoder", "sessions", "*.jsonl"))
	if len(files) != 1 {
		t.Fatalf("session files %v", files)
	}
	return files[0]
}

func TestRunOneTurnAndResume(t *testing.T) {
	cfg := testConfig(t)
	p := &fakeProvider{resps: []model.Response{answer("ok")}}
	var out bytes.Buffer
	if err := run(context.Background(), cfg, term("hi\n", &out), p); err != nil {
		t.Fatal(err)
	}
	if s := out.String(); !strings.Contains(s, "ok") || !strings.Contains(s, "$") {
		t.Fatalf("output %q", s)
	}
	path := onlySession(t, cfg.Root)
	evs, err := session.Read(path)
	if err != nil || evs[0].Kind != session.KindStart {
		t.Fatalf("first event %+v err %v", evs, err)
	}
	cfg.Resume = strings.TrimSuffix(filepath.Base(path), ".jsonl")
	p2 := &fakeProvider{resps: []model.Response{answer("again ok")}}
	if err := run(context.Background(), cfg, term("again\n", &out), p2); err != nil {
		t.Fatal(err)
	}
	msgs := slices.DeleteFunc(slices.Clone(p2.reqs[0].Messages), func(m model.Message) bool {
		return m.Role == model.RoleSystem // env block
	})
	if len(msgs) != 3 || msgs[0].Blocks[0].Text != "hi" || msgs[1].Blocks[0].Text != "ok" ||
		msgs[2].Blocks[0].Text != "again" {
		t.Fatalf("resumed messages %+v", msgs)
	}
	if onlySession(t, cfg.Root) != path {
		t.Fatal("resume must append to the same file")
	}
}

func TestRunQuietHidesBand(t *testing.T) {
	cfg := testConfig(t)
	cfg.Quiet = true
	var out bytes.Buffer
	p := &fakeProvider{resps: []model.Response{answer("ok")}}
	if err := run(context.Background(), cfg, term("hi\n", &out), p); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "$") {
		t.Fatalf("band shown with --quiet: %q", out.String())
	}
}

func TestRunEmptyInputExits(t *testing.T) {
	cfg := testConfig(t)
	p := &fakeProvider{resps: []model.Response{answer("ok")}}
	if err := run(context.Background(), cfg, term("\n\n", &bytes.Buffer{}), p); err != nil {
		t.Fatal(err)
	}
	if len(p.reqs) != 0 {
		t.Fatalf("blank lines must not call the model, got %d requests", len(p.reqs))
	}
}

func TestResumeMissing(t *testing.T) {
	cfg := testConfig(t)
	cfg.Resume = "nope"
	err := run(context.Background(), cfg, term("", &bytes.Buffer{}), &fakeProvider{})
	if err == nil {
		t.Fatal("want error for unknown session")
	}
}

// A crash after a tool_use leaves no results; resume must log the synthetic results it sends.
func TestResumeLogsInterruptedResults(t *testing.T) {
	cfg := testConfig(t)
	dir := filepath.Join(cfg.Root, ".clicoder", "sessions")
	w, err := session.Open(dir, "crashed")
	if err != nil {
		t.Fatal(err)
	}
	use := model.Message{Role: model.RoleAssistant, Blocks: []model.Block{
		{Kind: model.BlockToolUse, ToolID: "t1", ToolName: "read", Input: json.RawMessage(`{}`)},
	}}
	user := model.Message{Role: model.RoleUser, Blocks: []model.Block{{Kind: model.BlockText, Text: "q"}}}
	for _, e := range []session.Event{{Kind: session.KindUser, Msg: &user}, {Kind: session.KindAssistant, Msg: &use}} {
		if err := w.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	cfg.Resume = "crashed"
	p := &fakeProvider{resps: []model.Response{answer("ok")}}
	if err := run(context.Background(), cfg, term("next\n", &bytes.Buffer{}), p); err != nil {
		t.Fatal(err)
	}
	evs, err := session.Read(filepath.Join(dir, "crashed.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	logged := session.Derive(evs)
	if !slices.EqualFunc(logged[:len(p.reqs[0].Messages)], p.reqs[0].Messages, msgEqual) {
		t.Fatalf("sent messages are not what the log derives:\nsent %+v\nlog  %+v", p.reqs[0].Messages, logged)
	}
	if _, err := os.Stat(filepath.Join(dir, "crashed.jsonl")); err != nil {
		t.Fatal(err)
	}
}

func msgEqual(a, b model.Message) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

func term(in string, out io.Writer) *ui.Prompter {
	return &ui.Prompter{In: bufio.NewReader(strings.NewReader(in)), Out: out}
}

func testConfigAt(t *testing.T, root string, args ...string) config.Config {
	t.Helper()
	c, err := config.Load(append([]string{"--root", root}, args...), func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	c.Home = filepath.Join(root, "home") // never the real ~/.clicoder
	return c
}

func sessionID(t *testing.T, root string) string {
	t.Helper()
	return strings.TrimSuffix(filepath.Base(onlySession(t, root)), ".jsonl")
}
