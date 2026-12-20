package model

import "testing"

func TestValidEffort(t *testing.T) {
	cases := map[string]bool{"low": true, "max": true, "xhigh": true, "": false, "High": false, "fast": false}
	for e, want := range cases {
		if got := ValidEffort(e); got != want {
			t.Errorf("ValidEffort(%q) = %v, want %v", e, got, want)
		}
	}
}
