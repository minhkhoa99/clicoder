package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func rules(vs []Violation) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		out = append(out, v.Rule)
	}
	return out
}

func TestCheckFileLayout(t *testing.T) {
	tests := []struct {
		name string
		path string
		src  string
		want []string
	}{
		{"type outside definition file", "internal/a/loop.go", "package a\ntype X struct{}\n", []string{"file-layout"}},
		{"local type inside func", "internal/a/loop.go", "package a\nfunc f() { type y int }\n", []string{"file-layout"}},
		{"func in types file", "internal/a/types.go", "package a\nfunc f() {}\n", []string{"file-layout"}},
		{"method in enums file", "internal/a/enums.go", "package a\ntype R int\nfunc (R) M() {}\n", []string{"file-layout"}},
		{"split types file ok", "internal/a/types_usage.go", "package a\ntype U struct{}\n", nil},
		{"stringer file allowed", "internal/a/role_string.go", "package a\ntype R int\nfunc (R) String() string\n", nil},
		{"struct in ports", "internal/a/ports.go", "package a\ntype S struct{}\n", []string{"file-layout"}},
		{"interface in ports ok", "internal/a/ports.go", "package a\ntype P interface{ M() }\n", nil},
		{"func in errors", "internal/a/errors.go", "package a\nfunc f() {}\n", []string{"file-layout"}},
		{"type in errors", "internal/a/errors.go", "package a\ntype E struct{}\n", []string{"file-layout"}},
		{"errors vars ok", "internal/a/errors.go", "package a\nimport \"errors\"\nvar ErrX = errors.New(\"x\")\n", nil},
		{"test file may declare types", "internal/a/x_test.go", "package a\ntype fake struct{}\n", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := rules(CheckFile(tt.path, []byte(tt.src)))
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("rules = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFileTooLong(t *testing.T) {
	src := "package a\n" + strings.Repeat("\n", 250)
	got := rules(CheckFile("internal/a/x.go", []byte(src)))
	if strings.Join(got, ",") != "size" {
		t.Fatalf("rules = %v, want [size]", got)
	}
}

func TestFuncTooLong(t *testing.T) {
	src := "package a\nfunc f() {\n" + strings.Repeat("_ = 1\n", 49) + "}\n"
	got := rules(CheckFile("internal/a/x.go", []byte(src)))
	if strings.Join(got, ",") != "size" {
		t.Fatalf("51-line func: rules = %v, want [size]", got)
	}
	src = "package a\nfunc f() {\n" + strings.Repeat("_ = 1\n", 48) + "}\n"
	if got := CheckFile("internal/a/x.go", []byte(src)); len(got) != 0 {
		t.Fatalf("50-line func: got %v, want none", got)
	}
}

func TestImportDirection(t *testing.T) {
	const sdk = "github.com/anthropics/anthropic-sdk-go/v2"
	tests := []struct {
		pkg     string
		imports []string
		bad     bool
	}{
		{"clicoder/internal/llm", []string{"clicoder/internal/tool"}, true},
		{"clicoder/internal/model", []string{"clicoder/internal/session"}, true},
		{"clicoder/internal/agent", []string{"clicoder/internal/llm", "clicoder/internal/model"}, false},
		{"clicoder/internal/agent", []string{"clicoder/internal/evolve"}, true},
		{"clicoder/internal/llm", []string{sdk, sdk + "/option"}, false},
		{"clicoder/internal/agent", []string{sdk}, true},
		{"clicoder/cmd/clicoder", []string{"clicoder/internal/evolve", "fmt"}, false},
		{"clicoder/internal/unknown", []string{"clicoder/internal/model"}, true},
	}
	for _, tt := range tests {
		got := CheckImports(tt.pkg, tt.imports)
		if (len(got) > 0) != tt.bad {
			t.Errorf("%s imports %v: violations %v, want bad=%v", tt.pkg, tt.imports, got, tt.bad)
		}
		for _, v := range got {
			if v.Rule != "imports" {
				t.Errorf("rule = %q, want imports", v.Rule)
			}
		}
	}
}

func TestHookMode(t *testing.T) {
	files := map[string]string{
		"internal/model/loop.go": "package model\ntype X struct{}\n",
		"internal/model/ok.go":   "package model\nfunc f() {}\n",
	}
	read := func(p string) ([]byte, error) {
		s, ok := files[p]
		if !ok {
			return nil, fmt.Errorf("missing %s", p)
		}
		return []byte(s), nil
	}
	tests := []struct {
		path     string
		wantCode int
		wantErr  string
	}{
		{"internal/model/loop.go", 2, "file-layout"},
		{"internal/model/ok.go", 0, ""},
		{"README.md", 0, ""},
	}
	for _, tt := range tests {
		in := strings.NewReader(fmt.Sprintf(`{"tool_input":{"file_path":%q}}`, tt.path))
		var errOut bytes.Buffer
		code := runHook(in, &errOut, read)
		if code != tt.wantCode || !strings.Contains(errOut.String(), tt.wantErr) {
			t.Errorf("%s: code %d stderr %q, want %d containing %q", tt.path, code, errOut.String(), tt.wantCode, tt.wantErr)
		}
	}
}
