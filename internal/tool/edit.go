package tool

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var editSchema = json.RawMessage(`{"type":"object","additionalProperties":false,"required":["path","old","new"],` +
	`"properties":{"path":{"type":"string"},"old":{"type":"string"},"new":{"type":"string"}}}`)

// Spec describes edit to the model.
func (Edit) Spec() model.ToolSpec {
	return model.ToolSpec{
		Name:        "edit",
		Description: "Replace exact text old with new; old must occur once. Empty old creates a new file.",
		Schema:      editSchema,
	}
}

// Run applies one exact replacement, or creates the file when old is empty.
func (e Edit) Run(_ context.Context, input json.RawMessage) (string, error) {
	var a editArgs
	if err := decode(input, &a); err != nil {
		return "", err
	}
	if err := required("path", a.Path); err != nil {
		return "", err
	}
	if a.Old == nil || a.New == nil {
		return "", fmt.Errorf("%w: old and new are required", ErrBadInput)
	}
	p, err := Resolve(e.Root, a.Path)
	if err != nil {
		return "", err
	}
	if protected(e.Root, p) {
		return "", fmt.Errorf("%w: %s", ErrProtected, a.Path)
	}
	if *a.Old == "" {
		return create(p, a.Path, *a.New)
	}
	return replace(p, a.Path, *a.Old, *a.New)
}

func create(p, name, content string) (string, error) {
	if _, err := os.Stat(p); err == nil {
		return "", fmt.Errorf("%w: %s", ErrExists, name)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("edit: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", fmt.Errorf("edit: %w", err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("edit: %w", err)
	}
	return "created " + name, nil
}

func replace(p, name, old, repl string) (string, error) {
	info, err := os.Stat(p)
	if err != nil {
		return "", fmt.Errorf("edit: %w", err)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return "", fmt.Errorf("edit: %w", err)
	}
	s := string(data)
	if strings.Contains(s, "\r\n") {
		// read shows lines without \r, so the model sends LF text for CRLF files.
		old, repl = crlfOld(s, old), toCRLF(repl)
	}
	switch strings.Count(s, old) {
	case 0:
		return "", fmt.Errorf("%w in %s", ErrNoMatch, name)
	case 1:
	default:
		return "", fmt.Errorf("%w in %s", ErrAmbiguous, name)
	}
	if err := os.WriteFile(p, []byte(strings.Replace(s, old, repl, 1)), info.Mode().Perm()); err != nil {
		return "", fmt.Errorf("edit: %w", err)
	}
	return "edited " + name, nil
}

// crlfOld returns old as given when it occurs in s, else its CRLF form.
func crlfOld(s, old string) string {
	if strings.Contains(s, old) {
		return old
	}
	return toCRLF(old)
}

func toCRLF(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}
