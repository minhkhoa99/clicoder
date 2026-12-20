package llm

import "testing"

func TestProviderName(t *testing.T) {
	cases := map[string]string{
		"claude-opus-5-5": "Anthropic", "openai/gpt-5": "OpenAI", "deepseek/deepseek-chat": "DeepSeek",
		"gemini/gemini-3-pro": "Gemini", "ollama/qwen3": "ollama",
	}
	for id, want := range cases {
		if got := ProviderName(id); got != want {
			t.Errorf("%s: %s", id, got)
		}
	}
}
