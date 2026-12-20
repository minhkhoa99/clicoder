package tool

import (
	"clicoder/internal/model"
	"encoding/json"
	"strings"
	"testing"
)

// Strict tool use rejects these keywords with HTTP 400 on every request.
var unsupported = []string{
	"minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf",
	"minLength", "maxLength", "oneOf", "not", "if", "then", "else",
}

func TestSchemasStrictCompatible(t *testing.T) {
	s := NewSet(t.TempDir())
	tools := []interface{ Spec() model.ToolSpec }{s.Read, s.Grep, s.Edit, s.Shell, Skill{}}
	for _, tl := range tools {
		spec := tl.Spec()
		if n := len(strings.Fields(spec.Description)); n > 25 {
			t.Errorf("%s: description has %d words, max 25", spec.Name, n)
		}
		var v any
		if err := json.Unmarshal(spec.Schema, &v); err != nil {
			t.Fatalf("%s: %v", spec.Name, err)
		}
		checkSchema(t, spec.Name, v)
	}
}

func checkSchema(t *testing.T, name string, v any) {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	for _, k := range unsupported {
		if _, bad := m[k]; bad {
			t.Errorf("%s: schema uses unsupported keyword %q", name, k)
		}
	}
	if m["type"] == "object" && m["additionalProperties"] != false {
		t.Errorf("%s: object without additionalProperties:false", name)
	}
	for _, child := range m {
		if cm, ok := child.(map[string]any); ok {
			for _, c := range cm {
				checkSchema(t, name, c)
			}
			checkSchema(t, name, cm)
		}
	}
}
