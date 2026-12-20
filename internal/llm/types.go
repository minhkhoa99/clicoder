// Package llm talks to model providers. It is the only package that imports the Anthropic SDK.
package llm

import (
	"clicoder/internal/model"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// Anthropic streams requests to the Claude API.
type Anthropic struct {
	client anthropic.Client
}

// toolSchema is the subset of a JSON schema the SDK needs split out.
type toolSchema struct {
	Properties map[string]any `json:"properties"`
	Required   []string       `json:"required"`
}

// Router sends a request to the provider its model id names: "<provider>/<model>" goes to an
// OpenAI-compatible API (see endpoints), any other id to Anthropic.
type Router struct {
	Anthropic *Anthropic
	HTTP      *http.Client
	Getenv    func(string) string
	Extra     map[string]Endpoint // providers from config.json, over the built-ins of the same name
}

// Endpoint is one OpenAI-compatible provider: its base URL, the env var that holds its key ("" when it needs
// none), an optional env var overriding the URL, and the models it offers in /models.
type Endpoint struct {
	URL    string
	KeyEnv string
	URLEnv string
	Models []string
}

// modelList is the body of GET /models.
type modelList struct {
	Data []struct {
		ID string `json:"id"`
	} `json:"data"`
}

// OpenAI streams requests to an OpenAI-compatible chat completions API.
type OpenAI struct {
	BaseURL string // without the trailing /chat/completions
	Key     string
	HTTP    *http.Client
}

// chatRequest is the body of POST /chat/completions.
type chatRequest struct {
	Model         string        `json:"model"`
	Messages      []chatMessage `json:"messages"`
	Tools         []chatTool    `json:"tools,omitempty"`
	Stream        bool          `json:"stream"`
	StreamOptions streamOptions `json:"stream_options"`
}

type streamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type chatMessage struct {
	Role       string         `json:"role"`
	Content    string         `json:"content,omitempty"`
	ToolCalls  []chatToolCall `json:"tool_calls,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
}

type chatToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function chatFunction `json:"function"`
}

type chatFunction struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments"`
}

type chatTool struct {
	Type     string      `json:"type"`
	Function chatToolDef `json:"function"`
}

type chatToolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

// chatChunk is one streamed `data:` line.
type chatChunk struct {
	Choices []chatChoice `json:"choices"`
	Usage   *chatUsage   `json:"usage"`
	Error   *chatError   `json:"error"`
}

type chatChoice struct {
	Delta        chatDelta `json:"delta"`
	FinishReason string    `json:"finish_reason"`
}

type chatDelta struct {
	Content   string          `json:"content"`
	ToolCalls []chatCallDelta `json:"tool_calls"`
}

// chatCallDelta is a piece of one tool call; pieces with the same Index join up.
type chatCallDelta struct {
	Index    int          `json:"index"`
	ID       string       `json:"id"`
	Function chatFunction `json:"function"`
}

type chatUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	Details          struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	CacheHit int `json:"prompt_cache_hit_tokens"` // DeepSeek's name for cached tokens
}

type chatError struct {
	Message string `json:"message"`
}

// chatState collects a streamed reply.
type chatState struct {
	text  strings.Builder
	calls []chatToolCall
	resp  model.Response
}
