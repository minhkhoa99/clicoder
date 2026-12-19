// Package budget keeps tool output and token spend small. Pure: no IO.
package budget

// Limits bounds one tool output.
type Limits struct {
	MaxLines int
	MaxBytes int
}

// Price is dollars per million tokens.
type Price struct {
	In         float64
	Out        float64
	CacheRead  float64
	CacheWrite float64
}
