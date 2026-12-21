package tool

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var writeSchema = json.RawMessage(`{"type":"object","additionalProperties":false,"required":["path","content"],` +
	`"properties":{"path":{"type":"string"},"content":{"type":"string"}}}`)

// Spec describes write to the model.
func (Write) Spec() model.ToolSpec {
	return model.ToolSpec{
		Name:        "write",
		Description: "Write a whole file, creating it and its directories if needed.",
		Schema:      writeSchema,
	}
}

// Run writes content to path, keeping CRLF line ends when the file had them.
func (w Write) Run(_ context.Context, input json.RawMessage) (string, error) {
	var a writeArgs
	if err := decode(input, &a); err != nil {
		return "", err
	}
	if err := required("path", a.Path); err != nil {
		return "", err
	}
	if a.Content == nil {
		return "", fmt.Errorf("%w: content is required", ErrBadInput)
	}
	p, err := Resolve(w.Root, a.Path)
	if err != nil {
		return "", err
	}
	if protected(w.Root, p) {
		return "", fmt.Errorf("%w: %s", ErrProtected, a.Path)
	}
	content, mode := *a.Content, os.FileMode(0o644)
	if info, err := os.Stat(p); err == nil {
		mode = info.Mode().Perm()
		if old, err := os.ReadFile(p); err == nil && strings.Contains(string(old), "\r\n") {
			content = toCRLF(content)
		}
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", fmt.Errorf("write: %w", err)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		return "", fmt.Errorf("write: %w", err)
	}
	n := strings.Count(*a.Content, "\n")
	if *a.Content != "" && !strings.HasSuffix(*a.Content, "\n") {
		n++
	}
	return "wrote " + a.Path + " (" + strconv.Itoa(n) + " lines)", nil
}
