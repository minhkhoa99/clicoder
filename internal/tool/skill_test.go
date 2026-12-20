package tool

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestSkillRun(t *testing.T) {
	s := Skill{Skills: map[string]string{"b": "B body", "a": "A body"}}
	if out, err := s.Run(context.Background(), []byte(`{"name":"b"}`)); err != nil || out != "B body" {
		t.Fatalf("Run(b) = %q, %v", out, err)
	}
	_, err := s.Run(context.Background(), []byte(`{"name":"zz"}`))
	if !errors.Is(err, ErrBadInput) || !strings.Contains(err.Error(), "a, b") {
		t.Fatalf("Run(zz) err = %v", err)
	}
	if _, err := s.Run(context.Background(), []byte(`{}`)); !errors.Is(err, ErrBadInput) {
		t.Fatalf("Run({}) err = %v", err)
	}
}
