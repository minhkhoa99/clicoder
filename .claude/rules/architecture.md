# Architecture

Package-by-feature with a pure core. Chosen over clean/hexagonal (too much boilerplate)
and flat `main` (no boundaries past ~3k lines).

## Packages

| Package | Owns | Must not |
|---|---|---|
| `cmd/clicoder` | flag parsing, wiring structs together | contain logic |
| `internal/model` | DTOs + enums shared by 2+ packages | import any internal package |
| `internal/agent` | loop state, deciding next step | do HTTP/file/shell IO directly |
| `internal/llm` | provider HTTP + SSE parsing | know about tools or UI |
| `internal/tool` | executing one tool per file | call the LLM |
| `internal/budget` | max tokens, truncation, usage math | do IO |
| `internal/ui` | writing to the terminal | hold agent state |
| `internal/tui` | full-screen terminal UI: raw mode, input decoding, view state, layout, paint | hold agent state or import agent |
| `internal/config` | reading config/env | be imported by `model` |
| `internal/session` | append-only JSONL log; pure `Derive(events)` -> model history | rewrite or drop events |
| `internal/hook` | event bus (`pre-step`, `pre-request`, `pre-tool`, `post-tool`, `turn-end`), external hooks | mutate logged messages |
| `internal/harness` | layered harness files (embedded < `~/.clicoder` < `.clicoder`), prompt assembly order | call the LLM |
| `internal/evolve` | reflect -> probe (isolated worktree) -> compare -> adopt | run without the user invoking it |

## Dependency direction

`cmd -> evolve -> agent -> {llm, tool, budget, ui, tui, config, session, hook, harness} -> model`.
Never reverse, never sideways between packages on the same level. Shared data goes to `model`; shared behavior goes
behind an interface in the consumer's `ports.go`.

## Pure core, IO at edges

Logic that can be a pure func must be one: input values in, values out, no IO, no globals.
IO (network, files, processes, terminal) lives in thin funcs at package edges and takes
`context.Context` as first param.

## Interfaces

- Declare in the package that uses it, in `ports.go`.
- Only when there are 2+ implementations or a test needs a fake.
- Keep small: 1-3 methods.
