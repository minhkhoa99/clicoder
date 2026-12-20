package main

import "strings"

const (
	module = "clicoder"
	sdk    = "github.com/anthropics/anthropic-sdk-go"
)

var levels = map[string]int{
	"model": 0,
	"llm":   1, "tool": 1, "budget": 1, "ui": 1, "tui": 1, "config": 1, "session": 1, "hook": 1, "harness": 1,
	"agent":  2,
	"evolve": 3,
}

// level returns the dependency level of a module package, ok=false when unknown or unchecked.
func level(pkg string) (int, bool) {
	rest, found := strings.CutPrefix(pkg, module+"/")
	if !found {
		return 0, false
	}
	if strings.HasPrefix(rest, "cmd/") {
		return 4, true
	}
	name, found := strings.CutPrefix(rest, "internal/")
	if !found {
		return 0, false
	}
	name, _, _ = strings.Cut(name, "/")
	l, ok := levels[name]
	return l, ok
}

// CheckImports enforces one-way imports and keeps the SDK inside internal/llm.
func CheckImports(pkg string, imports []string) []Violation {
	var vs []Violation
	bad := func(msg string) { vs = append(vs, Violation{File: pkg, Rule: "imports", Msg: msg}) }
	from, known := level(pkg)
	if strings.HasPrefix(pkg, module+"/internal/") && !known {
		bad(pkg + " has no level; add it to archcheck levels")
		return vs
	}
	for _, imp := range imports {
		if strings.HasPrefix(imp, sdk) && pkg != module+"/internal/llm" {
			bad(imp + " may only be imported by internal/llm")
			continue
		}
		to, ok := level(imp)
		if ok && known && to >= from {
			bad(pkg + " must not import " + imp)
		}
	}
	return vs
}
