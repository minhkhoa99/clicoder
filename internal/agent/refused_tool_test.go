package agent

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"testing"
)

type toolSink struct{ calls []string }

func (*toolSink) OnText(string)                           {}
func (s *toolSink) OnTool(name string, _ json.RawMessage) { s.calls = append(s.calls, name) }

// A refused call is still shown, so the UI can tell the steps' texts apart.
func TestRefusedToolIsShown(t *testing.T) {
	call := model.Response{
		Stop: model.StopToolUse,
		Message: model.Message{Role: model.RoleAssistant, Blocks: []model.Block{
			{Kind: model.BlockToolUse, ToolID: "t1", ToolName: "edit", Input: json.RawMessage(`{}`)},
		}},
	}
	a, _ := newAgent(t, &fakeProvider{resps: []model.Response{call, text("ok")}}, fakeTool{name: "edit"})
	sink := &toolSink{}
	a.Sink, a.Cfg.Mode = sink, model.PermPlan
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	if len(sink.calls) != 1 || sink.calls[0] != "edit" {
		t.Fatal(sink.calls)
	}
}
