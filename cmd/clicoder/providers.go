package main

import (
	"clicoder/internal/config"
	"clicoder/internal/llm"
	"os"
)

// newRouter routes model ids to the built-in providers and to those config.json adds.
func newRouter(f config.File) *llm.Router {
	r := llm.NewRouter(os.Getenv)
	r.Extra = make(map[string]llm.Endpoint, len(f.Providers))
	for name, p := range f.Providers {
		r.Extra[name] = llm.Endpoint{URL: p.BaseURL, KeyEnv: p.KeyEnv, Models: p.Models}
	}
	return r
}
