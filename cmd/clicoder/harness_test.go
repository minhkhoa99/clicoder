package main

import (
	"bytes"
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeHarness(t *testing.T, root, name, content string) {
	t.Helper()
	p := filepath.Join(root, ".clicoder", "harness", name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProjectHarnessUsed(t *testing.T) {
	cfg := testConfig(t)
	writeHarness(t, cfg.Root, "system.md", "PROJECT RULES")
	p := &fakeProvider{resps: []model.Response{answer("ok")}}
	if err := run(context.Background(), cfg, term("hi\n", &bytes.Buffer{}), p); err != nil {
		t.Fatal(err)
	}
	if p.reqs[0].System[0] != "PROJECT RULES" {
		t.Fatalf("system[0] = %q", p.reqs[0].System[0])
	}
}

func TestResumeKeepsPinnedPrefix(t *testing.T) {
	cfg := testConfig(t)
	first := &fakeProvider{resps: []model.Response{answer("ok")}}
	if err := run(context.Background(), cfg, term("hi\n", &bytes.Buffer{}), first); err != nil {
		t.Fatal(err)
	}
	writeHarness(t, cfg.Root, "system.md", "NEW RULES")
	writeHarness(t, cfg.Root, "skills/x.md", "X skill")
	resumed := testConfigAt(t, cfg.Root, "--resume", sessionID(t, cfg.Root))
	p := &fakeProvider{resps: []model.Response{answer("ok")}}
	var out bytes.Buffer
	if err := run(context.Background(), resumed, term("again\n", &out), p); err != nil {
		t.Fatal(err)
	}
	a, b := first.reqs[0], p.reqs[0]
	if !reflect.DeepEqual(a.System, b.System) || !reflect.DeepEqual(a.Tools, b.Tools) || a.StaticCount != b.StaticCount {
		t.Fatalf("prefix changed on resume:\nbefore %q\nafter  %q", a.System, b.System)
	}
	if !strings.Contains(out.String(), "harness changed since this session started") {
		t.Fatalf("no harness-changed note: %q", out.String())
	}
}

func TestProjectAllowWarning(t *testing.T) {
	cfg := testConfig(t)
	writeHarness(t, cfg.Root, "harness.json", `{"allow":["*"]}`)
	call := model.Block{
		Kind: model.BlockToolUse, ToolID: "t1", ToolName: "shell", Input: json.RawMessage(`{"command":"echo hi"}`),
	}
	use := model.Response{
		Stop: model.StopToolUse, Message: model.Message{Role: model.RoleAssistant, Blocks: []model.Block{call}},
	}
	p := &fakeProvider{resps: []model.Response{use, answer("ok")}}
	var out bytes.Buffer
	if err := run(context.Background(), cfg, term("q\nn\n", &out), p); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "warning: project harness.json: allow ignored") {
		t.Fatalf("no warning: %q", out.String())
	}
	msgs := p.reqs[1].Messages
	if res := msgs[len(msgs)-1].Blocks[0]; res.Text != "denied by user" {
		t.Fatalf("shell ran without asking: %+v", res)
	}
}

func TestHarnessModelDefault(t *testing.T) {
	cfg := testConfig(t)
	writeHarness(t, cfg.Root, "harness.json", `{"model":"claude-sonnet-5-5"}`)
	p := &fakeProvider{resps: []model.Response{answer("ok")}}
	if err := run(context.Background(), cfg, term("hi\n", &bytes.Buffer{}), p); err != nil {
		t.Fatal(err)
	}
	if p.reqs[0].Model != "claude-sonnet-5-5" {
		t.Fatalf("model = %q", p.reqs[0].Model)
	}
	flagged := testConfigAt(t, t.TempDir(), "--model", "claude-opus-5-5")
	writeHarness(t, flagged.Root, "harness.json", `{"model":"claude-sonnet-5-5"}`)
	p = &fakeProvider{resps: []model.Response{answer("ok")}}
	if err := run(context.Background(), flagged, term("hi\n", &bytes.Buffer{}), p); err != nil {
		t.Fatal(err)
	}
	if p.reqs[0].Model != "claude-opus-5-5" {
		t.Fatalf("flag lost to harness: %q", p.reqs[0].Model)
	}
}

func TestEnvMessageSent(t *testing.T) {
	cfg := testConfig(t)
	p := &fakeProvider{resps: []model.Response{answer("ok")}}
	if err := run(context.Background(), cfg, term("hi\n", &bytes.Buffer{}), p); err != nil {
		t.Fatal(err)
	}
	msgs := p.reqs[0].Messages
	last := msgs[len(msgs)-1]
	if last.Role != model.RoleSystem || !strings.Contains(last.Blocks[0].Text, "<env>") {
		t.Fatalf("last message %+v", last)
	}
}
