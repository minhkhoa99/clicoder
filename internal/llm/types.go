// Package llm talks to model providers. It is the only package that imports the Anthropic SDK.
package llm

import "github.com/anthropics/anthropic-sdk-go/v2"

// Anthropic streams requests to the Claude API.
type Anthropic struct {
	client anthropic.Client
}

// toolSchema is the subset of a JSON schema the SDK needs split out.
type toolSchema struct {
	Properties map[string]any `json:"properties"`
	Required   []string       `json:"required"`
}
