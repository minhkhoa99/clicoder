package model

import (
	"fmt"
	"slices"
	"testing"
)

func TestPushRecent(t *testing.T) {
	if got := PushRecent([]string{"a", "b", "c"}, "b"); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Fatal(got)
	}
	var r []string
	for i := range 12 {
		r = PushRecent(r, fmt.Sprint(i))
	}
	if len(r) != 10 || r[0] != "11" || r[9] != "2" {
		t.Fatal(r)
	}
}
