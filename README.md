# clicoder

Lightweight CLI coding agent in Go: fast startup, low RAM, few tokens, native Windows.
Single static binary, standard library plus the official Anthropic SDK.

## Build and run

```bash
go build -trimpath -ldflags "-s -w" -o bin/clicoder.exe ./cmd/clicoder
bin/clicoder.exe                 # full-screen UI in the current directory
bin/clicoder.exe --repl          # line REPL with the AI
```

Release binaries for windows/linux/darwin × amd64/arm64 are attached to each `v*` tag.

| Command | What it does |
|---|---|
| `clicoder [flags]` | start a new session: the full-screen UI in a terminal, else the line REPL |
| `clicoder resume [id] [flags]` | continue a past session; without `id`, pick from the newest 20 |
| `clicoder fork [id] [flags]` | copy a past session to a new id and continue the copy; the original stays as it was |
| `clicoder evolve [flags]` | improve the harness from past sessions (see below) |

| Flag | Meaning |
|---|---|
| `--model` / `CLICODER_MODEL` | model id (default: `~/.clicoder/config.json`, then `harness.json`) |
| `--effort` | `low`, `medium`, `high`, `xhigh`, `max` |
| `--root` | project root (default: current directory) |
| `--resume <id>` | same as `clicoder resume <id>` |
| `--yes` | run shell commands without asking; the deny list still applies. In the UI: start in `bypass` mode |
| `--quiet` | hide the cost band after each turn; warnings still show |
| `--trust-hooks` | trust the project's `.clicoder/hooks.json` as it is now, then run |
| `--repl` | line REPL instead of the full-screen UI (`resume`, `fork`, `--resume`, `--trust-hooks` use it too, for now) |
| `--tui` | insist on the full-screen UI |

The full-screen UI streams the AI's answer as Markdown with highlighted code. Each tool call is a block,
`▸ Name arg`, marked `✓` or `✗` when done; Ctrl+O opens the last block (again: all, then closes them), showing up
to 200 lines of output. Edit and Write blocks are open from the start with a colored diff of the change. Keys: Enter sends, Esc (or Ctrl+C) stops a running answer, PgUp/PgDn scroll, Ctrl+Home/Ctrl+End jump to the top or
back to the end, `/` and Ctrl+P open the commands (`/new`, `/compact`, `/init` writes `AGENTS.md`, `/editor`, …),
`@` picks a file. Custom commands live in `.clicoder/commands/*.md`. An `AGENTS.md` at the project root is part of
the prompt. The session file is created with the first message.

`@path` in a message attaches that file (cut like the `read` tool: 180 lines; binary files and files over 8 MiB are
skipped) or a folder's list of names; the output of `!` is cut like a tool result.
`!command` runs a shell command at once, without asking (the deny list still applies); it shows as a Bash block and
its output goes to the model at the start of your next message. The mouse wheel scrolls and a click opens or closes a
tool block; to select text for copying hold Shift while dragging, or set `"mouse": false` in
`~/.clicoder/config.json` to leave the mouse to the terminal.

`/undo` puts back the files the last turn changed (its subagents' too), takes the turn out of what the model sees
and puts your message back in the input box; again goes back one more turn. Shell commands are not undone, files
over 1 MiB are not kept, and a file changed since the turn is listed before it is overwritten. A turn before a
compaction cannot be undone.

Permission modes (Shift+Tab in the UI): `ask` asks before edits and shell commands, `auto-edit` edits without
asking, `plan` is read-only, `bypass` (only with `--yes`) asks for nothing. The deny list blocks in
every mode. The line REPL works as `auto-edit` and asks `y/N`.

The UI asks in a dialog above the input: the diff or the full command, then `1` allow once, `2` always allow for
this session (every edit, or commands starting with the same two words, `npm test *`; still checked like `allow`,
ignored in `plan`, not offered for shells, interpreters or a flag as second word),
`3` deny; Tab on Deny adds a reason the model reads. ↑↓ then Enter picks too; Esc denies; Ctrl+C denies and stops.

Model and effort are fixed per session (changing them would throw away the prompt cache). In the UI, `/models`
picks a model (recent ones first; one whose key is not set is gray); with a conversation open, that starts a new
session, which `resume` can still reopen.

## Providers

| Model id | Provider | Key |
|---|---|---|
| `claude-opus-5-5`, `claude-…` | Anthropic | `ANTHROPIC_API_KEY` or `ant auth login` |
| `openai/<model>` | OpenAI | `OPENAI_API_KEY` |
| `deepseek/<model>` | DeepSeek | `DEEPSEEK_API_KEY` |
| `gemini/<model>` | Google Gemini (OpenAI-compatible endpoint) | `GEMINI_API_KEY` |

`OPENAI_BASE_URL`, `DEEPSEEK_BASE_URL` and `GEMINI_BASE_URL` point a provider at another
OpenAI-compatible server (a proxy, OpenRouter, Ollama…).

More OpenAI-compatible providers go in `~/.clicoder/config.json`, by hand or with `/connect` in the UI (name, base
URL, the env var that holds the key, model; it lists the server's models when it can):

```json
{
  "model": "claude-opus-5-5",
  "providers": {
    "openrouter": { "baseURL": "https://openrouter.ai/api/v1", "keyEnv": "OPENROUTER_API_KEY",
                    "models": ["qwen/qwen3-coder"] },
    "ollama":     { "baseURL": "http://localhost:11434/v1", "models": ["qwen3:8b"] }
  },
  "recent": ["claude-opus-5-5", "ollama/qwen3:8b"]
}
```

Then use `openrouter/qwen/qwen3-coder` or `ollama/qwen3:8b` as the model id. Keys are never written to the file:
`keyEnv` names the env var (none for Ollama). A provider named like a built-in one overrides its base URL (also over `OPENAI_BASE_URL` and the like)
and keeps the built-in key env var unless it names another. The
model is chosen by `--model`, then `CLICODER_MODEL`, then `config.json`'s `model` (which `/models` sets), then
`harness.json`.

Non-Anthropic models get no prompt-cache breakpoints (the providers cache on their own), no
`effort` or task budget, and no price in the cost band. Unknown models are assumed to have a
200k context window; set `contextWindow` in `harness.json` when yours differs.

## Harness

Everything around the model is plain files, merged in three layers; a higher layer replaces a
lower one file by file:

1. embedded defaults (in the binary);
2. `~/.clicoder/harness/` (yours, all projects);
3. `<project>/.clicoder/harness/` (this project).

| File | Role |
|---|---|
| `system.md`, `guardrails.md`, `tools.md` | system prompt, in that order (cached) |
| `lessons.md` | lessons `clicoder evolve` adopted |
| `skills/<name>.md` | skills the model loads on demand with the `skill` tool |
| `profiles/<name>.json` | subagent profiles for the `task` tool |
| `harness.json` | `model`, `effort`, `tools`, `allow`, `deny`, `test`, `taskBudget`, `contextWindow` |

`allow` and `deny` are shell command patterns: matching `allow` runs without asking, matching `deny`
never runs. Commands matching `test` report pass/fail in the cost band. A session keeps the prompt,
tools and skills it started with; resuming after the harness changed prints a note.

### Subagents

The `task` tool runs a subagent in its own session log with a profile from `profiles/`:

```json
{ "tools": ["read", "grep", "skill"], "effort": "low", "maxSteps": 30, "prompt": "You are a subagent. …" }
```

`model` (default: the parent's), `taskBudget` and `maxSteps` (1–50) are optional. The `task`
tool is offered only when at least one profile exists. The default profile `explore` is read-only.

## Hooks

`~/.clicoder/hooks.json` and `<project>/.clicoder/hooks.json` run commands on events:

```json
[
  { "event": "post-tool", "match": "edit", "command": "go vet ./...", "timeout": 30 },
  { "event": "pre-tool", "match": "shell", "command": "python check.py" }
]
```

- Events: `pre-step`, `pre-request`, `pre-tool`, `post-tool`, `turn-end`.
- `match` is a glob on the tool name, for `pre-tool` and `post-tool` only.
- The event payload arrives as JSON on stdin, with Claude Code's key names
  (`hook_event_name`, `session_id`, `tool_name`, `tool_input`, `tool_response`, …).
- Exit 0 continues; exit 2 blocks, and stderr goes to the model; any other code warns and continues.
  `timeout` is in seconds (default 10, max 600).
- A project's hooks run only after you trust them: review the file, then run
  `clicoder --trust-hooks`. Any change to the file needs trusting again.

## `clicoder evolve`

Learns from your sessions and proposes a better harness: **reflect** (the model reads a session
and proposes up to `k` edits) → **probe** (each candidate replays the session's first task in a
throwaway `git worktree`) → **compare** (deterministic score: done, tests, tokens) → **adopt**
(asks first, then writes the project layer and saves the old one under `history/<hash>/`).

| Flag | Meaning |
|---|---|
| `--session <id>` / `--last N` | which sessions to learn from (default: the newest one) |
| `--k N` | most candidates to probe, 1–5 (default 2) |
| `--budget 200k` | token budget for the whole run |
| `--yes` | adopt the winner without asking |
| `--global` | edit `~/.clicoder/harness` instead of the project's |
| `--rollback <hash>` | restore the harness saved under that hash |

Limits, by design:

- Only sessions started at the repository root, whose first turn finished, with an uncommitted
  diff ≤ 1 MiB, can be replayed. Untracked files are not replayed.
- Probes run in a clean worktree: gitignored files (`node_modules`, `.venv`, `.env`, builds) are
  missing, so tasks that need them never get a winner.
- Probes never ask: shell commands outside `allow` and your own `test` patterns are denied.
- Candidates replace whole files and edit only `system.md`, `tools.md` and `skills/<name>.md`,
  never `guardrails.md`.

## Sessions

Each session is an append-only log, `.clicoder/sessions/<id>.jsonl` (the folder ignores itself in
git). Everything the model saw can be rebuilt from it. Format: [docs/session-log.md](docs/session-log.md).

## Develop

```bash
go vet ./... && go test ./... && golangci-lint run && go run ./tools/archcheck ./...
```

Rules for contributors (and agents) are in `CLAUDE.md` and `.claude/rules/`.

## License

MIT
