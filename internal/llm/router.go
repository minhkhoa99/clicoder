package llm

import (
	"clicoder/internal/model"
	"cmp"
	"context"
	"fmt"
	"net/http"
	"strings"
)

// endpoints are the OpenAI-compatible providers a "<provider>/<model>" id can name.
var endpoints = map[string]endpoint{
	"openai":   {URL: "https://api.openai.com/v1", KeyEnv: "OPENAI_API_KEY", URLEnv: "OPENAI_BASE_URL"},
	"deepseek": {URL: "https://api.deepseek.com/v1", KeyEnv: "DEEPSEEK_API_KEY", URLEnv: "DEEPSEEK_BASE_URL"},
	"gemini": {
		URL: "https://generativelanguage.googleapis.com/v1beta/openai", KeyEnv: "GEMINI_API_KEY",
		URLEnv: "GEMINI_BASE_URL",
	},
}

// providerNames are the display names of the built-in providers.
var providerNames = map[string]string{"openai": "OpenAI", "deepseek": "DeepSeek", "gemini": "Gemini"}

// ProviderName is the provider a model id names, for display: "Anthropic" for ids without a
// "<provider>/" prefix, otherwise the built-in name or the prefix as written.
func ProviderName(modelID string) string {
	name, _, found := strings.Cut(modelID, "/")
	if !found {
		return "Anthropic"
	}
	return cmp.Or(providerNames[name], name)
}

// NewRouter routes to Anthropic or to an OpenAI-compatible provider by model id.
func NewRouter(getenv func(string) string) *Router {
	return &Router{Anthropic: NewAnthropic(), HTTP: &http.Client{}, Getenv: getenv}
}

// Stream sends req to the provider req.Model names, with the provider prefix stripped.
func (r *Router) Stream(ctx context.Context, req model.Request, onText func(string)) (model.Response, error) {
	name, id, found := strings.Cut(req.Model, "/")
	if !found {
		return r.Anthropic.Stream(ctx, req, onText)
	}
	ep, ok := endpoints[name]
	if !ok {
		return model.Response{}, fmt.Errorf("llm: model %q: %w", req.Model, ErrUnknownProvider)
	}
	key := r.Getenv(ep.KeyEnv)
	if key == "" {
		return model.Response{}, fmt.Errorf("llm: %s: %w: set %s", name, ErrNoKey, ep.KeyEnv)
	}
	req.Model = id
	o := OpenAI{BaseURL: cmp.Or(r.Getenv(ep.URLEnv), ep.URL), Key: key, HTTP: r.HTTP}
	return o.Stream(ctx, req, onText)
}
