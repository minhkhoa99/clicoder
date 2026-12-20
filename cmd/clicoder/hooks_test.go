package main

import (
	"bytes"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func writeHooksJSON(t *testing.T, root, body string) {
	t.Helper()
	p := filepath.Join(root, ".clicoder", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func call(id, name, input string) model.Response {
	return model.Response{Stop: model.StopToolUse, Message: model.Message{Role: model.RoleAssistant, Blocks: []model.Block{
		{Kind: model.BlockToolUse, ToolID: id, ToolName: name, Input: json.RawMessage(input)},
	}}}
}

func TestUntrustedProjectHookSkipped(t *testing.T) {
	cfg := testConfig(t)
	touch := "touch marker.txt"
	if runtime.GOOS == "windows" {
		touch = "New-Item -ItemType File marker.txt | Out-Null"
	}
	hooks, _ := json.Marshal(map[string]any{"hooks": []map[string]string{{"event": "pre-step", "command": touch}}})
	writeHooksJSON(t, cfg.Root, string(hooks))
	var out bytes.Buffer
	p := &fakeProvider{resps: []model.Response{answer("ok"), answer("ok")}}
	if err := run(context.Background(), cfg, term("hi\n", &out), p); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(cfg.Root, "marker.txt")
	if _, err := os.Stat(marker); err == nil || !strings.Contains(out.String(), "--trust-hooks") {
		t.Fatalf("untrusted hook ran or no warning: %q", out.String())
	}
	trusted := testConfigAt(t, cfg.Root, "--trust-hooks")
	if err := run(context.Background(), trusted, term("hi\n", &bytes.Buffer{}), p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("trusted hook did not run: %v", err)
	}
}

func TestHookBlocksShell(t *testing.T) {
	cfg := testConfigAt(t, t.TempDir(), "--trust-hooks")
	writeHooksJSON(t, cfg.Root, `{"hooks":[{"event":"pre-tool","match":"shell","command":"exit 2"}]}`)
	p := &fakeProvider{resps: []model.Response{call("t1", "shell", `{"command":"echo hi"}`), answer("ok")}}
	if err := run(context.Background(), cfg, term("hi\n", &bytes.Buffer{}), p); err != nil {
		t.Fatal(err)
	}
	msgs := p.reqs[1].Messages
	res := msgs[len(msgs)-1].Blocks[0]
	if res.Kind != model.BlockToolResult || !strings.HasPrefix(res.Text, "blocked by hook") {
		t.Fatalf("result %+v", res)
	}
}

func TestTaskWiredWhenProfiles(t *testing.T) {
	cfg := testConfig(t)
	p := &fakeProvider{resps: []model.Response{
		call("k1", "task", `{"profile":"explore","prompt":"look"}`), answer("found"), answer("done"),
	}}
	if err := run(context.Background(), cfg, term("hi\n", &bytes.Buffer{}), p); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range p.reqs[0].Tools {
		names = append(names, s.Name)
	}
	if !slices.Contains(names, "task") {
		t.Fatalf("tools %v", names)
	}
	files, _ := filepath.Glob(filepath.Join(cfg.Root, ".clicoder", "sessions", "*.jsonl"))
	parents := map[string]bool{}
	for _, f := range files {
		evs, err := session.Read(f)
		if err != nil {
			t.Fatal(err)
		}
		if st := evs[0].Start; st != nil && st.Parent != "" {
			parents[st.Parent] = true
		}
	}
	if len(files) != 2 || len(parents) != 1 {
		t.Fatalf("%d session files, parents %v", len(files), parents)
	}
	for id := range parents {
		if _, err := os.Stat(filepath.Join(cfg.Root, ".clicoder", "sessions", id+".jsonl")); err != nil {
			t.Fatalf("child names parent %s that has no log", id)
		}
	}
	if last := p.reqs[2].Messages; textOfBlocks(last[len(last)-1]) != "found" {
		t.Fatalf("parent got %+v", last[len(last)-1])
	}
}

func textOfBlocks(m model.Message) string {
	for _, b := range m.Blocks {
		if b.Kind == model.BlockToolResult {
			return b.Text
		}
	}
	return ""
}
