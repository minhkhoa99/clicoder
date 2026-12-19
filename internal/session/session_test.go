package session

import (
	"clicoder/internal/model"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var at = time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)

func userEv(text string) Event {
	return Event{Kind: KindUser, At: at, Msg: &model.Message{
		Role: model.RoleUser, Blocks: []model.Block{{Kind: model.BlockText, Text: text}},
	}}
}

func assistantEv(blocks ...model.Block) Event {
	return Event{Kind: KindAssistant, At: at, Msg: &model.Message{Role: model.RoleAssistant, Blocks: blocks}}
}

func toolUse(id string) model.Block {
	return model.Block{Kind: model.BlockToolUse, ToolID: id, ToolName: "read", Input: json.RawMessage(`{"path":"a"}`)}
}

func resultsEv(ids ...string) Event {
	m := model.Message{Role: model.RoleUser}
	for _, id := range ids {
		m.Blocks = append(m.Blocks, model.Block{Kind: model.BlockToolResult, ToolID: id, Text: "ok"})
	}
	return Event{Kind: KindToolResults, At: at, Msg: &m}
}

func TestAppendReadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	raw := json.RawMessage(`{"type":"thinking","thinking":"","signature":"abc"}`)
	want := []Event{
		{Kind: KindStart, At: at, Start: &Start{Model: "claude-opus-5-5", Effort: "medium", HarnessHash: "h", Cwd: "c"}},
		userEv("hi"),
		assistantEv(model.Block{Kind: model.BlockThinking, Raw: raw}),
	}
	w, err := Open(dir, "s1")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range want {
		if err := w.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := Read(filepath.Join(dir, "s1.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip mismatch:\n got %+v\nwant %+v", got, want)
	}
	if string(got[2].Msg.Blocks[0].Raw) != string(raw) {
		t.Fatalf("raw bytes changed: %s", got[2].Msg.Blocks[0].Raw)
	}
}

func TestOpenAppendsToExisting(t *testing.T) {
	dir := t.TempDir()
	for _, text := range []string{"a", "b"} {
		w, err := Open(dir, "s1")
		if err != nil {
			t.Fatal(err)
		}
		if err := w.Append(userEv(text)); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Read(filepath.Join(dir, "s1.jsonl"))
	if err != nil || len(got) != 2 {
		t.Fatalf("got %d events, err %v; want 2", len(got), err)
	}
}

func TestReadIgnoresTruncatedTail(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.jsonl")
	line, _ := json.Marshal(userEv("hi"))
	if err := os.WriteFile(p, append(line, []byte("\n{\"kind\":2,")...), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Read(p)
	if err != nil || len(got) != 1 {
		t.Fatalf("got %d events, err %v; want 1, nil", len(got), err)
	}
}

func TestReadMissing(t *testing.T) {
	if _, err := Read(filepath.Join(t.TempDir(), "none.jsonl")); err != ErrNotFound {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func roles(ms []model.Message) []model.Role {
	out := make([]model.Role, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.Role)
	}
	return out
}

func TestDeriveOrder(t *testing.T) {
	text := model.Block{Kind: model.BlockText, Text: "done"}
	got := Derive([]Event{userEv("q"), assistantEv(toolUse("t1")), resultsEv("t1"), assistantEv(text)})
	want := []model.Role{model.RoleUser, model.RoleAssistant, model.RoleUser, model.RoleAssistant}
	if !reflect.DeepEqual(roles(got), want) {
		t.Fatalf("roles = %v, want %v", roles(got), want)
	}
}

func TestDeriveSkipsMetaEvents(t *testing.T) {
	evs := []Event{
		{Kind: KindStart, At: at, Start: &Start{}},
		{Kind: KindRequestMeta, At: at, Meta: &RequestMeta{PrefixHash: "p"}},
		{Kind: KindTurnEnd, At: at, Turn: &TurnEnd{Status: "done"}},
	}
	if got := Derive(evs); len(got) != 0 {
		t.Fatalf("got %d messages, want 0", len(got))
	}
}

func TestDeriveInterruptedToolUse(t *testing.T) {
	got := Derive([]Event{userEv("q"), assistantEv(toolUse("t1"), toolUse("t2"))})
	if len(got) != 3 {
		t.Fatalf("got %d messages, want 3", len(got))
	}
	last := got[2]
	if last.Role != model.RoleUser || len(last.Blocks) != 2 {
		t.Fatalf("last = %+v, want user with 2 results", last)
	}
	for i, id := range []string{"t1", "t2"} {
		b := last.Blocks[i]
		if b.Kind != model.BlockToolResult || b.ToolID != id || !b.IsError || b.Text != "interrupted" {
			t.Errorf("block %d = %+v", i, b)
		}
	}
}

func TestNewIDFormat(t *testing.T) {
	a, b := NewID(), NewID()
	if a == b || len(a) != len("20261219-150405-abcdef") || !strings.Contains(a, "-") {
		t.Fatalf("ids %q %q", a, b)
	}
}
