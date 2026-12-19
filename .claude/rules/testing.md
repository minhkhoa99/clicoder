---
paths:
  - "**/*_test.go"
---

# Testing

- Table-driven tests next to the code: `x.go` -> `x_test.go`.
- Pure core needs no network, files or fakes: pass values, check values.
- `llm` tests use `httptest.Server` serving recorded SSE; no real API calls.
- `tool` tests use `t.TempDir()`; never touch the repo tree.
- Fakes for interfaces live in the test file that needs them.
- Run with `go test ./...`; race check before release: `go test -race ./...`.
