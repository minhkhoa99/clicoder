package model

import "testing"

func TestValidEffort(t *testing.T) {
	for e, want := range map[string]bool{"low": true, "max": true, "xhigh": true, "": false, "High": false, "fast": false} {
		if got := ValidEffort(e); got != want {
			t.Errorf("ValidEffort(%q) = %v, want %v", e, got, want)
		}
	}
}
