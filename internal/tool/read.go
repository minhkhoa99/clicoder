package tool

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// defaultReadLimit leaves room under the agent's 200-line output budget for the footer.
const defaultReadLimit = 180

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
	data, err := os.ReadFile(p)
	if err != nil {
		return "", fmt.Errorf("read: %w", err)
	}
	text, _ := decodeText(data)
	return readLines(ctx, text, max(a.Offset, 1), cmpOr(a.Limit, defaultReadLimit))
}

func readLines(ctx context.Context, data []byte, offset, limit int) (string, error) {
	var b strings.Builder
	more := 0
	eachLine(data, func(n int, line []byte) bool {
		if n >= offset+limit {
			more = n
			return false
		}
		if n >= offset {
			b.WriteString(strconv.Itoa(n) + "\t" + clip(string(line), 0, readLineRunes) + "\n")
		}
		return n%1000 != 0 || ctx.Err() == nil
	})
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if more > 0 {
		b.WriteString("[more lines: use offset " + strconv.Itoa(more) + "]\n")
	}
	return b.String(), nil
}

func cmpOr(v, def int) int {
	if v > 0 {
		return v
	}
	return def
}
