package llm

import (
	"bytes"
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Stream sends req to <BaseURL>/chat/completions and parses the SSE reply.
// ponytail: no effort, max_tokens or task budget sent: names and limits differ per provider and
// model (DeepSeek chat caps at 8K, non-reasoning OpenAI models reject reasoning_effort).
func (o OpenAI) Stream(ctx context.Context, req model.Request, onText func(string)) (model.Response, error) {
	body, err := json.Marshal(chatBody(req))
	if err != nil {
		return model.Response{}, fmt.Errorf("llm request: %w", err)
	}
	url := strings.TrimSuffix(o.BaseURL, "/") + "/chat/completions"
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return model.Response{}, fmt.Errorf("llm request: %w", err)
	}
	hr.Header.Set("Content-Type", "application/json")
	if o.Key != "" { // a local server (Ollama) needs none
		hr.Header.Set("Authorization", "Bearer "+o.Key)
	}
	resp, err := o.HTTP.Do(hr)
	if err != nil {
		return model.Response{}, fmt.Errorf("llm send: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // read side; read errors surface below
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return model.Response{}, fmt.Errorf("llm: %s: %s", resp.Status, bytes.TrimSpace(msg))
	}
	return readChat(resp.Body, onText)
}

// chatBody maps a request to the chat completions shape. Pure.
func chatBody(req model.Request) chatRequest {
	out := chatRequest{
		Model: req.Model, Stream: true, StreamOptions: streamOptions{IncludeUsage: true},
		Messages: []chatMessage{{Role: "system", Content: strings.Join(req.System, "\n\n")}},
	}
	for _, s := range req.Tools {
		out.Tools = append(out.Tools, chatTool{Type: "function", Function: chatToolDef{
			Name: s.Name, Description: s.Description, Parameters: s.Schema,
		}})
	}
	for _, m := range req.Messages {
		out.Messages = append(out.Messages, chatMessages(m)...)
	}
	return out
}

// chatMessages maps one message. Thinking blocks are not sent back: these APIs do not take them.
// Tool results become role "tool" messages, which must come right after the assistant's calls.
func chatMessages(m model.Message) []chatMessage {
	switch m.Role {
	case model.RoleSystem:
		return []chatMessage{{Role: "system", Content: textOf(m)}}
	case model.RoleAssistant:
		return []chatMessage{assistantMessage(m)}
	}
	var out []chatMessage
	var text strings.Builder
	for _, b := range m.Blocks {
		switch b.Kind {
		case model.BlockToolResult:
			content := b.Text
			if b.IsError {
				content = "error: " + content
			}
			out = append(out, chatMessage{Role: "tool", ToolCallID: b.ToolID, Content: content})
		case model.BlockText:
			text.WriteString(b.Text)
		}
	}
	if text.Len() > 0 {
		out = append(out, chatMessage{Role: "user", Content: text.String()})
	}
	return out
}

func assistantMessage(m model.Message) chatMessage {
	out := chatMessage{Role: "assistant"}
	var text strings.Builder
	for _, b := range m.Blocks {
		switch b.Kind {
		case model.BlockText:
			text.WriteString(b.Text)
		case model.BlockToolUse:
			out.ToolCalls = append(out.ToolCalls, chatToolCall{
				ID: b.ToolID, Type: "function", Function: chatFunction{Name: b.ToolName, Arguments: string(b.Input)},
			})
		}
	}
	out.Content = text.String()
	return out
}
