package config

import (
	"errors"
	"testing"
)

func TestLoadEvolve(t *testing.T) {
	e, err := LoadEvolve(nil)
	if err != nil || e.K != 2 || e.Last != 1 || e.Budget != 200000 || e.Root == "" || e.Yes || e.Global {
		t.Fatalf("defaults %+v, err %v", e, err)
	}
	if e, err = LoadEvolve([]string{"--budget", "1.5M", "--yes", "--global", "--session", "s1"}); err != nil ||
		e.Budget != 1500000 || !e.Yes || !e.Global || e.Session != "s1" {
		t.Fatalf("parsed %+v, err %v", e, err)
	}
	if e, err = LoadEvolve([]string{"--rollback", "abc"}); err != nil || e.Rollback != "abc" {
		t.Fatalf("rollback %+v, err %v", e, err)
	}
	for _, bad := range [][]string{
		{"--k", "6"},
		{"--k", "0"},
		{"--last", "0"},
		{"--session", "x", "--last", "2"},
		{"--budget", "lots"},
	} {
		if _, err := LoadEvolve(bad); !errors.Is(err, ErrBadFlag) {
			t.Errorf("%v: err = %v", bad, err)
		}
	}
}

func TestParseBudget(t *testing.T) {
	for in, want := range map[string]int{"200000": 200000, "200k": 200000, "200K": 200000, "1.5M": 1500000} {
		if got, err := ParseBudget(in); err != nil || got != want {
			t.Errorf("%s: %d, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "0", "-5k", "k", "2x"} {
		if _, err := ParseBudget(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestLoadEvolveRejectsArgs(t *testing.T) {
	if _, err := LoadEvolve([]string{"3f2a9c1b0d4e", "--yes"}); !errors.Is(err, ErrBadFlag) {
		t.Fatalf("err = %v", err)
	}
}
