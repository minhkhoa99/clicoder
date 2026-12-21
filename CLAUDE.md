# clicoder

Lightweight CLI coding agent in Go (like opencode, lighter).
Targets: startup < 20ms, idle RAM < 30MB, minimal AI tokens, native Windows + cross-build.

Status: Plans 1–4 built (base agent; layered harness + cache; hooks, subagents, test status; `clicoder evolve`).
Also built: OpenAI-compatible provider (`openai/`, `deepseek/`, `gemini/` model ids), `resume`/`fork`,
CI + release workflows. Session log format: `docs/session-log.md`.
TUI (`clicoder` in a terminal; `--repl` for the line REPL; design `docs/superpowers/specs/2026-12-20-tui-design.md`
and `2026-12-20-tui-modes-layout-design.md`): phases 1–3 of 5 built (input box, status line, `/` popup +
Ctrl+P palette, Shift+Tab permission modes ask/auto-edit/plan/bypass, `@` files, `/editor`, custom commands; the AI
with streaming Markdown, highlighted code, scrolling, `/new` `/compact` `/init`, `AGENTS.md`; providers from
`config.json`, `/connect`, `/models`) and phase 4a (plan 9: tool blocks with ✓/✗ and Ctrl+O, diffs, the permission
dialog with session "always" grants and deny reasons, `write` and `glob` tools) and phase 4b (plan 10: `@path`
attachments, `!` shell commands, mouse wheel and click) and phase 4c (plan 11: `/undo`, with file-before and rewind
log events).
A run with a real key is still to do. **Next:** phase 5 (`/sessions`: reopen a session in the UI). See "Next up" in
the backlog.
Open work: `docs/superpowers/backlog.md`. Designs in `docs/superpowers/specs/`:
`2026-12-19-architecture-style-design.md` (layout, style) and `2026-12-19-harness-design.md`
(harness, session log, hooks, cache, evolve, Anthropic details).

## Commands

```bash
go build -trimpath -ldflags "-s -w" -o bin/clicoder.exe ./cmd/clicoder
go install -trimpath -ldflags "-s -w" ./cmd/clicoder   # `clicoder` on PATH (%USERPROFILE%\go\bin)
go test ./...
go vet ./...
golangci-lint run
go generate ./...            # stringer: String() for enums
go run ./tools/archcheck ./... # architecture rules (also runs as PostToolUse hook)
```

Release build: `CGO_ENABLED=0` + flags above → single static binary.

## Layout

```
cmd/clicoder/     entry: flags + wiring only, no logic
internal/model/   shared DTOs + enums; imports no internal package
internal/agent/   agent loop: send -> run tools -> send results
internal/llm/     HTTP + SSE streaming; one file per provider
internal/tool/    agent tools (read, grep, glob, edit, write, shell); one file per tool
internal/budget/  token limits, tool-output truncation, usage counting
internal/ui/      terminal output (plain ANSI)
internal/tui/     full-screen terminal UI: raw mode, input, layout, paint
internal/config/  flags, env, ~/.clicoder/config.json
internal/session/ append-only JSONL log; Derive(events) -> messages
internal/hook/    event bus + external hooks over stdio
internal/harness/ layered harness files; fixed-order prompt assembly
internal/evolve/  `clicoder evolve`: reflect -> probe -> compare -> adopt
tools/archcheck/  linter for the rules below
```

Imports are one-way: `cmd -> evolve -> agent -> {llm, tool, budget, ui, tui, config, session, hook, harness} -> model`.

## Hard rules

Details load from `.claude/rules/` when you touch `.go` files.

- `type` declarations only in `types.go`, `enums.go`, `ports.go`, `errors.go` (and `_test.go`).
  All other files: funcs and methods only.
- File <= 250 lines, func <= 50 lines, nesting <= 3, params <= 4, line <= 120 chars.
- Standard library only, except `github.com/anthropics/anthropic-sdk-go/v2` inside `internal/llm`.
  Any other dependency needs a written reason in the commit.
- Model-visible means logged: never edit or drop earlier messages; append only (cache + preserved thinking).
- Pure core: request building, truncation, token math are pure funcs. IO only at the edges.

## Workflow

- Before saying done: `go vet ./...`, `go test ./...`, `golangci-lint run` pass.
- New package: use skill `new-package`. New agent tool: use skill `new-tool`.
- After a non-trivial change: run agent `arch-reviewer`.
- Design docs go in `docs/superpowers/specs/YYYY-MM-DD-<topic>-design.md`.
