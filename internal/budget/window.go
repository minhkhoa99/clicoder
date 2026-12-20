package budget

// Windows is each model's context window in tokens.
var Windows = map[string]int{
	"claude-opus-5-5":   1_000_000,
	"claude-sonnet-5-5": 1_000_000,
	"claude-haiku-5-5":  1_000_000,
}

// defaultWindow is assumed for unknown models: small enough to compact before a 400.
const defaultWindow = 200_000

// Window is the context window for model: override if set, else the table.
func Window(model string, override int) int {
	if override > 0 {
		return override
	}
	if w, ok := Windows[model]; ok {
		return w
	}
	return defaultWindow
}

// ShouldCompact reports whether a request of used input tokens passed 70% of window.
func ShouldCompact(used, window int) bool {
	return used*10 > window*7
}
