package budget

import "clicoder/internal/model"

// Cost is the dollar cost of u at price p.
func Cost(u model.Usage, p Price) float64 {
	return (float64(u.Input)*p.In + float64(u.Output)*p.Out +
		float64(u.CacheRead)*p.CacheRead + float64(u.CacheWrite)*p.CacheWrite) / 1e6
}

// Add sums two usages.
func Add(a, b model.Usage) model.Usage {
	return model.Usage{
		Input: a.Input + b.Input, Output: a.Output + b.Output,
		CacheRead: a.CacheRead + b.CacheRead, CacheWrite: a.CacheWrite + b.CacheWrite,
	}
}

// CacheRatio is the share of input tokens served from cache; 0 when there is no input.
func CacheRatio(u model.Usage) float64 {
	total := u.Input + u.CacheRead + u.CacheWrite
	if total == 0 {
		return 0
	}
	return float64(u.CacheRead) / float64(total)
}
