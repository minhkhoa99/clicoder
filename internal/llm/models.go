package llm

import (
	"regexp"
	"strconv"
)

var modelID = regexp.MustCompile(`^claude-(opus|sonnet|haiku|fable|mythos)-(\d+)(?:-(\d+))?`)

// adaptiveThinking reports whether model takes thinking {type: adaptive} and effort.
// Claude 4.6+ (Opus/Sonnet) and every 5.x model do; Haiku 4.5 and older take budget_tokens.
// Unknown ids are assumed current.
func adaptiveThinking(model string) bool {
	m := modelID.FindStringSubmatch(model)
	if m == nil {
		return !legacyID(model)
	}
	major, _ := strconv.Atoi(m[2])
	minor, _ := strconv.Atoi(m[3])
	return major >= 5 || major == 4 && minor >= 6 && m[1] != "haiku"
}

// serverFallback reports whether model offers server-side refusal fallback:
// Fable, Mythos and Opus 5+. Haiku 5.5 has none; others are not documented.
func serverFallback(model string) bool {
	m := modelID.FindStringSubmatch(model)
	if m == nil {
		return false
	}
	major, _ := strconv.Atoi(m[2])
	return m[1] == "fable" || m[1] == "mythos" || m[1] == "opus" && major >= 5
}

// legacyID matches the old "claude-3-..." naming.
func legacyID(model string) bool {
	return regexp.MustCompile(`^claude-\d`).MatchString(model)
}
