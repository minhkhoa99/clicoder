package tool

import (
	"bufio"
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const defaultReadLimit = 400

var readSchema = json.RawMessage(`{"type":"object","additionalProperties":false,"required":["path"],` +
	`"properties":{"path":{"type":"string"},"offset":{"type":"integer","description":"first line, 1-based"},` +
	`"limit":{"type":"integer","description":"number of lines"}}}`)

// Spec describes read to the model.
func (Read) Spec() model.ToolSpec {
	return model.ToolSpec{
		Name:        "read",
		Description: "Read a text file. Lines are numbered. Use offset and limit (1-based) to read a range.",
		Schema:      readSchema,
	}
}

// Run returns lines offset..offset+limit-1 as "N\tline".
func (r Read) Run(ctx context.Context, input json.RawMessage) (string, error) {
	var a readArgs
	if err := decode(input, &a); err != nil {
		return "", err
	}
	if err := required("path", a.Path); err != nil {
		return "", err
	}
	p, err := Resolve(r.Root, a.Path)
	if err != nil {
		return "", err
	}
	f, err := os.Open(p)
	if err != nil {
		return "", fmt.Errorf("read: %w", err)
	}
	defer func() { _ = f.Close() }() // read-only
	return readLines(ctx, f, max(a.Offset, 1), cmpOr(a.Limit, defaultReadLimit))
}

func readLines(ctx context.Context, f *os.File, offset, limit int) (string, error) {
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	var b strings.Builder
	for n := 1; sc.Scan() && n < offset+limit; n++ {
		if n%1000 == 0 && ctx.Err() != nil {
			return "", ctx.Err()
		}
		if n >= offset {
			b.WriteString(strconv.Itoa(n) + "\t" + sc.Text() + "\n")
		}
	}
	if err := sc.Err(); err != nil {
		return "", fmt.Errorf("read: %w", err)
	}
	return b.String(), nil
}

func cmpOr(v, def int) int {
	if v > 0 {
		return v
	}
	return def
}
