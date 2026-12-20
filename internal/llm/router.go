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
var endpoints = map[string]Endpoint{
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
	ep, ok := r.endpoint(name)
	if !ok {
		return model.Response{}, fmt.Errorf("llm: model %q: %w", req.Model, ErrUnknownProvider)
	}
	var key string
	if ep.KeyEnv != "" {
		key = r.Getenv(ep.KeyEnv)
	}
	if key == "" && ep.KeyEnv != "" {
		return model.Response{}, fmt.Errorf("llm: %s: %w: set %s", name, ErrNoKey, ep.KeyEnv)
	}
	req.Model = id
	var envURL string
	if ep.URLEnv != "" {
		envURL = r.Getenv(ep.URLEnv)
	}
	o := OpenAI{BaseURL: cmp.Or(envURL, ep.URL), Key: key, HTTP: r.HTTP}
	return o.Stream(ctx, req, onText)
}

// endpoint is the provider name names: a built-in, with a config.json entry of the same name over it.
func (r *Router) endpoint(name string) (Endpoint, bool) {
	ep, ok := endpoints[name]
	x, extra := r.Extra[name]
	if !extra {
		return ep, ok
	}
	if !ok {
		return x, true
	}
	ep.URL, ep.URLEnv = x.URL, ""           // config.json's URL beats the env one: /connect lists the server turns use
	ep.KeyEnv = cmp.Or(x.KeyEnv, ep.KeyEnv) // omitted: the built-in key env still applies
	if x.Models != nil {
		ep.Models = x.Models
	}
	return ep, true
}
