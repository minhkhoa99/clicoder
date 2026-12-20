package hook

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestBusOrderAndBlock(t *testing.T) {
	var b Bus
	var ran []int
	for i, block := range []bool{false, true, false} {
		b.On(PreTool, func(context.Context, Payload) Result {
			ran = append(ran, i)
			if block {
				return Result{Block: true, Reason: "r1"}
			}
			return Result{}
		})
	}
	r := b.Fire(context.Background(), PreTool, Payload{})
	if !r.Block || r.Reason != "r1" || !slices.Equal(ran, []int{0, 1}) {
		t.Fatalf("result %+v, ran %v", r, ran)
	}
}

func TestBusInputReplace(t *testing.T) {
	var b Bus
	var seen string
	b.On(PreTool, func(context.Context, Payload) Result { return Result{Input: json.RawMessage(`{"command":"b"}`)} })
	b.On(PreTool, func(_ context.Context, p Payload) Result { seen = string(p.Input); return Result{} })
	r := b.Fire(context.Background(), PreTool, Payload{Input: json.RawMessage(`{"command":"a"}`)})
	if seen != `{"command":"b"}` || string(r.Input) != `{"command":"b"}` {
		t.Fatalf("seen %s, result %s", seen, r.Input)
	}
}

func TestBusNil(t *testing.T) {
	var b *Bus
	if r := b.Fire(context.Background(), PreStep, Payload{}); !reflect.DeepEqual(r, Result{}) {
		t.Fatalf("nil bus result %+v", r)
	}
}

func TestBusOtherEventNotFired(t *testing.T) {
	var b Bus
	b.On(PostTool, func(context.Context, Payload) Result { return Result{Block: true} })
	if b.Fire(context.Background(), PreTool, Payload{}).Block {
		t.Fatal("post-tool handler ran for pre-tool")
	}
}

func TestNames(t *testing.T) {
	for n, s := range map[Name]string{
		PreStep: "pre-step", PreRequest: "pre-request", PreTool: "pre-tool", PostTool: "post-tool", TurnEnd: "turn-end",
	} {
		if got, ok := ParseName(s); n.Event() != s || !ok || got != n {
			t.Errorf("%v: Event %q, ParseName %v %v", n, n.Event(), got, ok)
		}
	}
	if _, ok := ParseName("pre-tools"); ok {
		t.Error("pre-tools parsed")
	}
}

func TestPayloadJSON(t *testing.T) {
	p := Payload{Event: "pre-tool", Session: "s1", Cwd: "/r", Tool: "shell", Input: json.RawMessage(`{"command":"ls"}`)}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if want := []string{"cwd", "hook_event_name", "session_id", "tool_input", "tool_name"}; !slices.Equal(keys, want) {
		t.Fatalf("keys %v, want %v", keys, want)
	}
}

// post-tool always carries the result, even an empty, successful one.
func TestPostToolPayloadKeys(t *testing.T) {
	out, isErr := "", false
	b, err := json.Marshal(Payload{Event: "post-tool", Tool: "edit", Output: &out, IsError: &isErr})
	js := string(b)
	if err != nil || !strings.Contains(js, `"tool_response":""`) || !strings.Contains(js, `"is_error":false`) {
		t.Fatalf("payload %s, %v", b, err)
	}
}
