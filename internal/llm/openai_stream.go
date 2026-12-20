package llm

import (
	"bufio"
	"bytes"
	"clicoder/internal/model"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// readChat reads a chat completions SSE stream, calling onText per text delta.
func readChat(r io.Reader, onText func(string)) (model.Response, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	st := chatState{resp: model.Response{Stop: model.StopOther}}
	for sc.Scan() {
		data, ok := bytes.CutPrefix(sc.Bytes(), []byte("data:"))
		data = bytes.TrimSpace(data)
		if !ok || len(data) == 0 {
			continue
		}
		if string(data) == "[DONE]" {
			break
		}
		if err := st.add(data, onText); err != nil {
			return model.Response{}, err
		}
	}
	if err := sc.Err(); err != nil {
		return model.Response{}, fmt.Errorf("llm stream: %w", err)
	}
	st.resp.Message = chatReply(st.text.String(), st.calls)
	if len(st.calls) > 0 && st.resp.Stop == model.StopEndTurn {
		st.resp.Stop = model.StopToolUse // Gemini ends tool calls with "stop"
	}
	return st.resp, nil
}

// add folds one chunk into the reply.
func (st *chatState) add(data []byte, onText func(string)) error {
	var c chatChunk
	if err := json.Unmarshal(data, &c); err != nil {
		return fmt.Errorf("llm stream: %w", err)
	}
	if c.Error != nil {
		return fmt.Errorf("llm stream: %s", c.Error.Message)
	}
	if c.Usage != nil {
		st.resp.Usage = usageOf(*c.Usage)
	}
	for _, ch := range c.Choices {
		st.text.WriteString(ch.Delta.Content)
		if ch.Delta.Content != "" {
			onText(ch.Delta.Content)
		}
		st.calls = joinCalls(st.calls, ch.Delta.ToolCalls)
		if ch.FinishReason != "" {
			st.resp.Stop = finishOf(ch.FinishReason)
		}
	}
	return nil
}

// joinCalls adds each delta's argument piece to the call at its index. A new id at an index
// that already has another one starts a new call: Gemini sends whole parallel calls all at index 0.
// Id and name are set once, since some servers repeat them in every piece.
func joinCalls(calls []chatToolCall, deltas []chatCallDelta) []chatToolCall {
	for _, d := range deltas {
		i := d.Index
		for len(calls) <= i {
			calls = append(calls, chatToolCall{Type: "function"})
		}
		if d.ID != "" && calls[i].ID != "" && d.ID != calls[i].ID {
			calls, i = append(calls, chatToolCall{Type: "function"}), len(calls)
		}
		c := &calls[i]
		c.ID = cmp.Or(c.ID, d.ID)
		c.Function.Name = cmp.Or(c.Function.Name, d.Function.Name)
		c.Function.Arguments += d.Function.Arguments
	}
	return calls
}

// chatReply builds the assistant message. Pure.
func chatReply(text string, calls []chatToolCall) model.Message {
	m := model.Message{Role: model.RoleAssistant, Blocks: make([]model.Block, 0, 1+len(calls))}
	if text != "" {
		m.Blocks = append(m.Blocks, model.Block{Kind: model.BlockText, Text: text})
	}
	for i, c := range calls {
		m.Blocks = append(m.Blocks, model.Block{
			Kind: model.BlockToolUse, ToolID: cmpID(c.ID, i), ToolName: c.Function.Name, Input: argsOf(c.Function.Arguments),
		})
	}
	return m
}

// argsOf keeps arguments that are a JSON object. Anything else is wrapped so the session log
// stays valid JSON; the tool then rejects the unknown field and the model sees why.
func argsOf(s string) json.RawMessage {
	s = strings.TrimSpace(s)
	if s == "" {
		return json.RawMessage("{}")
	}
	if json.Valid([]byte(s)) && strings.HasPrefix(s, "{") {
		return json.RawMessage(s)
	}
	b, _ := json.Marshal(map[string]string{"invalid_json_arguments": s}) // a map of strings always marshals
	return b
}

// cmpID gives a call an id when the provider sent none; results are matched by id.
func cmpID(id string, i int) string {
	if id != "" {
		return id
	}
	return "call_" + strconv.Itoa(i)
}

func usageOf(u chatUsage) model.Usage {
	cached := max(u.Details.CachedTokens, u.CacheHit)
	return model.Usage{Input: u.PromptTokens - cached, Output: u.CompletionTokens, CacheRead: cached}
}

func finishOf(r string) model.StopReason {
	switch r {
	case "stop":
		return model.StopEndTurn
	case "tool_calls", "function_call":
		return model.StopToolUse
	case "length":
		return model.StopMaxTokens
	case "content_filter":
		return model.StopRefusal
	}
	return model.StopOther
}
