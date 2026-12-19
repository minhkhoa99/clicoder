---
paths:
  - "**/*.go"
---

# Go style

## Short and readable

- Return early. No `else` after `return`.
- No stutter: `llm.Client`, not `llm.LLMClient`.
- No getters/setters; export the field.
- Comments explain why, never what.
- No DI framework; wire by hand in `cmd/clicoder/main.go`.
- Prefer zero-value-usable structs.

## Errors

- Wrap once with context: `fmt.Errorf("llm send: %w", err)`.
- Compare with `errors.Is/As` against sentinels in `errors.go`.
- No `panic` outside `main`. Never ignore an error silently.

## Performance

- Standard library only: `net/http`, `encoding/json`, `bufio`, `os/exec`, `flag`.
  Single exception: `github.com/anthropics/anthropic-sdk-go/v2`, imported only in `internal/llm`.
- No heavy `init()`; load config lazily.
- Stream SSE with `bufio.Scanner`; print chunks as they arrive, never buffer whole responses.
- One shared `http.Client`.
- `context.Context` first param on anything doing IO, so Ctrl+C cancels immediately.
- Preallocate slices when size is known; `strings.Builder` for concatenation.
- No reflection beyond `encoding/json`; no goroutine per token.
