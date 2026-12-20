package tool

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

var skillSchema = json.RawMessage(`{"type":"object","additionalProperties":false,"required":["name"],` +
	`"properties":{"name":{"type":"string"}}}`)

// Spec describes skill to the model.
func (Skill) Spec() model.ToolSpec {
	return model.ToolSpec{
		Name:        "skill",
		Description: "Load a skill's instructions by name. Available skills are listed in the system prompt.",
		Schema:      skillSchema,
	}
}

// Run returns the named skill's body.
func (s Skill) Run(_ context.Context, input json.RawMessage) (string, error) {
	var a skillArgs
	if err := decode(input, &a); err != nil {
		return "", err
	}
	if err := required("name", a.Name); err != nil {
		return "", err
	}
	body, ok := s.Skills[a.Name]
	if !ok {
		names := strings.Join(slices.Sorted(maps.Keys(s.Skills)), ", ")
		return "", fmt.Errorf("%w: no skill %q; available: %s", ErrBadInput, a.Name, names)
	}
	return body, nil
}
