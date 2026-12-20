package llm

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
)

// anthropicModels are offered in /models; any other claude-* id still works with --model.
var anthropicModels = []string{"claude-fable-5-2", "claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"}

// Choices lists the models the UI offers: Anthropic's, then each provider's by name. Anthropic's are never
// marked keyless: the SDK can also take a key from `ant auth login`, which clicoder cannot see.
func Choices(extra map[string]Endpoint, getenv func(string) string) []model.ModelChoice {
	out := make([]model.ModelChoice, 0, len(anthropicModels))
	for _, m := range anthropicModels {
		out = append(out, model.ModelChoice{ID: m, Provider: "Anthropic"})
	}
	r := Router{Extra: extra}
	all := maps.Clone(endpoints)
	maps.Copy(all, extra)
	for _, n := range slices.Sorted(maps.Keys(all)) {
		ep, _ := r.endpoint(n)
		var noKey string
		if ep.KeyEnv != "" && getenv(ep.KeyEnv) == "" {
			noKey = ep.KeyEnv
		}
		for _, m := range ep.Models {
			id := n + "/" + m
			out = append(out, model.ModelChoice{ID: id, Provider: ProviderName(id), NoKey: noKey})
		}
	}
	return out
}

// Models lists the models the API offers (GET /models), sorted.
func (o OpenAI) Models(ctx context.Context) ([]string, error) {
	url := strings.TrimSuffix(o.BaseURL, "/") + "/models"
	hr, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("llm models: %w", err)
	}
	if o.Key != "" {
		hr.Header.Set("Authorization", "Bearer "+o.Key)
	}
	resp, err := o.HTTP.Do(hr)
	if err != nil {
		return nil, fmt.Errorf("llm models: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // read side; read errors surface below
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return nil, fmt.Errorf("llm models: %s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	var l modelList
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&l); err != nil {
		return nil, fmt.Errorf("llm models: %w", err)
	}
	ids := make([]string, 0, len(l.Data))
	for _, d := range l.Data {
		ids = append(ids, d.ID)
	}
	slices.Sort(ids)
	return ids, nil
}
