package agent

import (
	"clicoder/internal/model"
	"fmt"
	"slices"
)

// Specs returns the tools' specs in order.
func Specs(tools []Tool) []model.ToolSpec {
	out := make([]model.ToolSpec, 0, len(tools))
	for _, t := range tools {
		out = append(out, t.Spec())
	}
	return out
}

// Select returns the tools named in names, in that order.
func Select(all []Tool, names []string) ([]Tool, error) {
	out := make([]Tool, 0, len(names))
	for i, n := range names {
		if slices.Contains(names[:i], n) {
			return nil, fmt.Errorf("%w %q", ErrDuplicateTool, n)
		}
		t := findIn(all, n)
		if t == nil {
			return nil, fmt.Errorf("%w %q", ErrUnknownTool, n)
		}
		out = append(out, t)
	}
	return out, nil
}

func findIn(tools []Tool, name string) Tool {
	for _, t := range tools {
		if t.Spec().Name == name {
			return t
		}
	}
	return nil
}
