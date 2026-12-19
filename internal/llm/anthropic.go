package llm

import (
	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// NewAnthropic builds a provider. With no options the SDK resolves credentials itself
// (ANTHROPIC_API_KEY, or the profile from `ant auth login`).
func NewAnthropic(opts ...option.RequestOption) *Anthropic {
	return &Anthropic{client: anthropic.NewClient(opts...)}
}
