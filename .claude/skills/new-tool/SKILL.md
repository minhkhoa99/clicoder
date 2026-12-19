---
name: new-tool
description: Add a new agent tool (like read, grep, edit, bash) to internal/tool. Use when the agent needs a new capability.
---

# New agent tool

1. Read the `Tool` interface in `internal/agent/ports.go`. Implement exactly that; do not
   widen the interface for one tool.
2. Create `internal/tool/<name>.go` with funcs/methods only.
   - Args/result structs go in `internal/tool/types.go`.
   - Errors go in `internal/tool/errors.go`.
3. Keep the tool's description sent to the model short (one sentence, < 25 words) and its
   parameter schema minimal: every tool definition costs tokens on every request.
4. Pass output through `internal/budget` truncation before returning it. Never return
   unbounded file contents or command output.
5. Take `context.Context` and honor cancellation (`exec.CommandContext` for processes).
6. Register the tool where tools are wired (see `cmd/clicoder/main.go`).
7. Test in `internal/tool/<name>_test.go` with `t.TempDir()`; table-driven.
8. Run `go vet ./...`, `go test ./...`, then agent `arch-reviewer`.
