package budget

// Prices per model, $/MTok. Cache write = 1.25x input (5-minute TTL).
var Prices = map[string]Price{
	"claude-opus-5-5":   {In: 4, Out: 20, CacheRead: 0.20, CacheWrite: 5.00},
	"claude-sonnet-5-5": {In: 2, Out: 10, CacheRead: 0.10, CacheWrite: 2.50},
	// Haiku 5.5 cache read assumed 0.1x input; verify against live pricing.
	"claude-haiku-5-5": {In: 0.10, Out: 0.50, CacheRead: 0.01, CacheWrite: 0.125},
}
