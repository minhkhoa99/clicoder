# Plan 1 — Foundation + Base Agent Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A working `clicoder` REPL on Windows: streams Claude answers, runs read/grep/edit/shell tools with approval, logs every model-visible event append-only, resumes sessions, and prints a cost/cache band after each turn.

**Architecture:** Package-by-feature with a pure core (`model`, `session.Derive`, `budget`, request building) and IO at the edges (`llm`, `tool`, `ui`, `cmd`). Definitions live only in `types.go`/`enums.go`/`ports.go`/`errors.go`, enforced by `tools/archcheck` and a Claude Code PostToolUse hook. Later plans: 2 = layered harness + lessons/skills/compaction/env messages; 3 = hooks + subagents + test status; 4 = evolve.

**Tech Stack:** Go 1.24 (stdlib), `github.com/anthropics/anthropic-sdk-go/v2` (only in `internal/llm`), dev tools `golangci-lint` v2, `stringer`.

**Spec:** `docs/superpowers/specs/2026-12-19-architecture-style-design.md`, `docs/superpowers/specs/2026-12-19-harness-design.md`. Project rules: `CLAUDE.md`, `.claude/rules/*.md`.

## Global Constraints

- Module `clicoder`, binary `clicoder`, `go 1.24`.
- Only non-stdlib import: `github.com/anthropics/anthropic-sdk-go/v2`, only inside `internal/llm`.
- `type` declarations only in `types.go`, `enums.go`, `ports.go`, `errors.go`, `_test.go`; those files hold no funcs (except generated `*_string.go`).
- File ≤ 250 lines, func ≤ 50 lines, nesting ≤ 3, params ≤ 4, line ≤ 120.
- Imports one-way: `cmd -> evolve -> agent -> {llm, tool, budget, ui, config, session, hook, harness} -> model`; no same-level imports.
- Enums persisted in logs (`EventKind`, `Role`, `BlockKind`, `StopReason`): append new values at the end, never reorder.
- Append-only history: never edit, reorder or drop logged events or earlier messages; assistant blocks re-sent byte-identical (`Block.Raw`).
- Default model `claude-opus-5-5`, effort `medium`, thinking `adaptive`, `max_tokens` 64000, streaming.
- Server refusal fallback: beta `server-side-fallback-2026-07-01` + `fallbacks: "default"`; check stop reason before reading content.
- Tools: `strict: true`, `eager_input_streaming: true`, sorted by name; no forced `tool_choice`; all `tool_result`s of one step in one user message; failures as `is_error: true`.
- Cache: one explicit `cache_control` breakpoint on the last static system block + top-level automatic caching; 5-minute TTL.
- Tool output truncation: 200 lines / 16KB, head+tail, marker `[cắt N dòng; dùng grep hoặc read với dải dòng]`.
- Tool descriptions ≤ 25 words.
- File tools refuse paths outside the project root. Shell: `pwsh` if on PATH, else `powershell.exe -NoProfile -Command`; non-Windows `sh -c`.
- Approval: file edits inside root run without asking; `shell` asks unless the command matches an allow pattern; deny patterns always block; `--yes` skips asking (deny still applies).
- Sessions at `.clicoder/sessions/<id>.jsonl`.
- SDK names: never guess. Use the `claude-api` skill (`go/claude-api/README.md`, `streaming.md`, `tool-use.md`) and compile-fix against errors.

## Review Focus

1. Ctrl+C during a tool run: turn stops, every `tool_use` in the log still gets a `tool_result` (`is_error`, "cancelled"), so the next request is valid. → test in Task 9.
2. Resuming a log that ends with an unanswered `tool_use` (crash/kill): `Derive` adds synthetic `is_error` results "interrupted". → test in Task 4.
3. Windows path tricks: `..\..\x`, `C:\other`, mixed slashes, drive-letter case, symlink leaving root → rejected. → test in Task 6.
4. CRLF files: `edit` matches text written with `\n` against `\r\n` files only when exact; on success line endings are preserved. → test in Task 6.
5. Huge or single-line output (1MB, no newlines, binary bytes): truncated by bytes, valid UTF-8 out. → test in Task 5.

---

### Task 1: Repo bootstrap + lint config

**Files:**
- Create: `go.mod`, `.golangci.yml`, `cmd/clicoder/main.go` (placeholder `func main() {}`), `README.md` (5 lines: what, build, run)
- Modify: `.gitignore` (add `/.clicoder/sessions/`)

**Interfaces:**
- Produces: module path `clicoder`; lint entry `golangci-lint run`.

- [ ] **Step 1: `git init`, create `go.mod` (`module clicoder`, `go 1.24`).**
- [ ] **Step 2: Install dev tools:** `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest` and `go install golang.org/x/tools/cmd/stringer@latest`. Verify `golangci-lint version` prints v2.
- [ ] **Step 3: Write `.golangci.yml` (v2 format):** linters `revive` (rules `file-length-limit` max 250 skip comments+blank, `function-length` 50 lines/0 statements, `argument-limit` 4), `lll` (120), `nestif` (min-complexity 4), `gocognit` (15), `staticcheck`, `errcheck`; formatter `gofumpt`. Exclude `_string.go` from revive.
- [ ] **Step 4: Verify:** `go build ./... && go vet ./... && golangci-lint run` → exit 0.
- [ ] **Step 5: Commit** `chore: bootstrap module and lint config`.

### Task 2: archcheck + PostToolUse hook

**Files:**
- Create: `tools/archcheck/main.go`, `tools/archcheck/check.go`, `tools/archcheck/imports.go`, `tools/archcheck/hook.go`, `tools/archcheck/types.go`, `tools/archcheck/check_test.go`, `tools/archcheck/testdata/...`
- Modify: `.claude/settings.json` (add hook), `CLAUDE.md` (archcheck line: remove "once implemented")

**Interfaces:**
- Produces: `CheckFile(path string, src []byte) []Violation`, `CheckImports(pkgPath string, imports []string) []Violation`; `Violation{File string; Line int; Rule string; Msg string}`; CLI `archcheck ./...` (exit 1 on violations) and `archcheck --hook` (stdin JSON `{"tool_input":{"file_path":...}}`; checks that file if `.go`; violations on stderr, exit 2; otherwise exit 0).

- [ ] **Step 1: Write failing tests** (table-driven, sources inline):
  - `TestTypeOutsideDefinitionFile`: `type X struct{}` in `loop.go` → 1 violation, rule `file-layout`.
  - `TestFuncInTypesFile`: `func f(){}` in `types.go` → rule `file-layout`.
  - `TestStringerFileAllowed`: method in `role_string.go` → none.
  - `TestPortsOnlyInterfaces`: struct in `ports.go` → violation; `errors.go` with a func → violation.
  - `TestTestFileMayDeclareTypes`: type in `x_test.go` → none.
  - `TestFileTooLong`: 251 lines → rule `size`; `TestFuncTooLong`: 51-line func → rule `size`.
  - `TestImportDirection`: `clicoder/internal/llm` importing `clicoder/internal/tool` → `imports`; `internal/model` importing any `clicoder/internal/...` → `imports`; `internal/agent` importing `internal/llm` → none; non-`internal/llm` importing `github.com/anthropics/anthropic-sdk-go/v2` → `imports`.
  - `TestHookMode`: stdin with a bad `.go` file path → exit 2 + stderr contains rule; non-`.go` path → exit 0.
- [ ] **Step 2: Run** `go test ./tools/archcheck/` → FAIL (undefined).
- [ ] **Step 3: Implement** with `go/parser` + `go/ast`. Levels for imports: `model`=0; `llm, tool, budget, ui, config, session, hook, harness`=1; `agent`=2; `evolve`=3; `cmd/...`=4. A package may import internal packages of strictly lower level only.
- [ ] **Step 4: Run** `go test ./tools/archcheck/` → PASS; `go run ./tools/archcheck ./...` → exit 0.
- [ ] **Step 5: Register hook** in `.claude/settings.json`: `hooks.PostToolUse[{matcher:"Edit|Write", hooks:[{type:"command", command:"go run ./tools/archcheck --hook"}]}]`. Verify by asking Claude Code to write a `type` into a non-definition file: the hook message appears. Revert that file.
- [ ] **Step 6: Commit** `feat(archcheck): enforce file layout, size and import rules`.

### Task 3: `internal/model` — shared DTOs and enums

**Files:**
- Create: `internal/model/types.go`, `internal/model/enums.go`, generated `*_string.go`, `internal/model/enums_test.go`

**Interfaces:**
- Produces:
  - `type Role uint8` — `RoleUser`, `RoleAssistant`.
  - `type BlockKind uint8` — `BlockText`, `BlockThinking`, `BlockToolUse`, `BlockToolResult`.
  - `type StopReason uint8` — `StopEndTurn`, `StopToolUse`, `StopMaxTokens`, `StopRefusal`, `StopOther`.
  - `Block{Kind BlockKind; Text string; ToolID string; ToolName string; Input json.RawMessage; IsError bool; Raw json.RawMessage}` — `Raw` = provider's exact JSON for assistant blocks.
  - `Message{Role Role; Blocks []Block}`
  - `ToolSpec{Name, Description string; Schema json.RawMessage}`
  - `Request{Model, Effort string; System []string; StaticCount int; Tools []ToolSpec; Messages []Message; MaxTokens int}` — `StaticCount` = number of leading `System` sections that are static (breakpoint after them).
  - `Usage{Input, Output, CacheRead, CacheWrite int}`
  - `Response{Message Message; Stop StopReason; Usage Usage; RefusalCategory string}`
  - All with lower-camel json tags.

- [ ] **Step 1: Write failing test** `TestEnumsStableAndNamed`: `RoleUser==0`, `RoleAssistant==1`, `BlockToolResult==3`, `StopRefusal==3`; `RoleAssistant.String()=="RoleAssistant"`.
- [ ] **Step 2: Run** `go test ./internal/model/` → FAIL.
- [ ] **Step 3: Write `types.go`, `enums.go`** (`//go:generate stringer -type=Role,BlockKind,StopReason`), run `go generate ./...`.
- [ ] **Step 4: Run** `go test ./internal/model/ && go run ./tools/archcheck ./...` → PASS.
- [ ] **Step 5: Commit** `feat(model): shared message, request and usage types`.

### Task 4: `internal/session` — append-only log + Derive

**Files:**
- Create: `internal/session/types.go`, `enums.go`, `errors.go`, `writer.go`, `reader.go`, `derive.go`, `id.go`, `*_test.go`

**Interfaces:**
- Consumes: `model.Message`, `model.Usage`, `model.Block`.
- Produces:
  - `type EventKind uint8` — `KindStart`, `KindUser`, `KindAssistant`, `KindToolResults`, `KindRequestMeta`, `KindTurnEnd` (Plans 2–4 append `KindCompaction`, `KindSubagentLink`).
  - `Event{Kind EventKind; At time.Time; Start *Start; Msg *model.Message; Usage *model.Usage; Stop model.StopReason; Meta *RequestMeta; Turn *TurnEnd}`
  - `Start{Model, Effort, HarnessHash, Cwd string}`; `RequestMeta{PrefixHash, ToolsHash string}`; `TurnEnd{Status string; Usage model.Usage; Steps int}`
  - `NewID() string` (UTC `20061219-150405` + 6 hex random)
  - `Open(dir, id string) (*Writer, error)` — creates/append file `<dir>/<id>.jsonl`; `(*Writer).Append(e Event) error` (buffered); `(*Writer).Flush() error`; `(*Writer).Close() error`
  - `Read(path string) ([]Event, error)` — tolerates a truncated last line (ignored).
  - `Derive(events []Event) []model.Message` — pure.
  - `ErrNotFound`.

- [ ] **Step 1: Write failing tests:**
  - `TestAppendReadRoundTrip`: append Start, User, Assistant (with `Raw` = `{"type":"thinking","thinking":"","signature":"abc"}`), Flush, Read → equal events; `Raw` bytes identical.
  - `TestReadIgnoresTruncatedTail`: file ending with `{"kind":2,` → events before it returned, no error.
  - `TestDeriveOrder`: User, Assistant(tool_use id t1), ToolResults(t1), Assistant(text) → 4 messages roles user/assistant/user/assistant.
  - `TestDeriveSkipsMetaEvents`: Start/RequestMeta/TurnEnd produce no messages.
  - `TestDeriveInterruptedToolUse` (Review Focus 2): last Assistant has tool_use t1,t2 and no ToolResults → Derive appends one user message with two `BlockToolResult` (`IsError`, Text `interrupted`, ToolIDs t1,t2).
- [ ] **Step 2: Run** `go test ./internal/session/` → FAIL.
- [ ] **Step 3: Implement.** JSON lines via `json.Encoder` on a `bufio.Writer`; reader via `bufio.Scanner` with 16MB buffer.
- [ ] **Step 4: Run** tests + archcheck → PASS.
- [ ] **Step 5: Commit** `feat(session): append-only jsonl log and pure Derive`.

### Task 5: `internal/budget` — truncation, usage, cost

**Files:**
- Create: `internal/budget/types.go`, `truncate.go`, `cost.go`, `prices.go`, `*_test.go`

**Interfaces:**
- Consumes: `model.Usage`.
- Produces:
  - `Limits{MaxLines, MaxBytes int}`; `DefaultLimits = Limits{200, 16 << 10}`
  - `Truncate(s string, lim Limits) (out string, cut bool)` — keeps head half + tail half (lines first, then bytes), inserts `[cắt N dòng; dùng grep hoặc read với dải dòng]` (N = dropped lines; for byte cuts N = dropped lines inside the cut, min 0); output valid UTF-8 (`strings.ToValidUTF8`).
  - `Price{In, Out, CacheRead, CacheWrite float64}` ($ per MTok)
  - `Prices = map[string]Price{"claude-opus-5-5": {4, 20, 0.20, 5.00}, "claude-sonnet-5-5": {2, 10, 0.10, 2.50}, "claude-haiku-5-5": {0.10, 0.50, 0.01, 0.125}}` (cache write = 1.25× input, 5-min TTL; Haiku cache-read value: verify against live pricing, comment it)
  - `Cost(u model.Usage, p Price) float64`; `Add(a, b model.Usage) model.Usage`; `CacheRatio(u model.Usage) float64` = CacheRead / (Input+CacheRead+CacheWrite), 0 when denominator 0.

- [ ] **Step 1: Write failing tests:**
  - `TestTruncateShortUnchanged`: 10 lines → same string, `cut==false`.
  - `TestTruncateLines`: 1000 lines `line-i` → contains `line-0`, `line-999`, marker with `800`, `cut==true`.
  - `TestTruncateSingleHugeLine` (Review Focus 5): 1MB `a` no newline → `len(out) <= 16<<10 + 100`, marker present.
  - `TestTruncateInvalidUTF8`: bytes `\xff\xfe` repeated 40k → `utf8.ValidString(out)`.
  - `TestCost`: `{Input:1e6, Output:1e6, CacheRead:1e6, CacheWrite:1e6}` with opus price → `29.20`.
  - `TestCacheRatio`: `{Input:100, CacheRead:900}` → `0.9`.
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** → PASS + archcheck.
- [ ] **Step 5: Commit** `feat(budget): output truncation, usage math, price table`.

### Task 6: `internal/tool` — read, grep, edit + path guard

**Files:**
- Create: `internal/tool/types.go`, `errors.go`, `guard.go`, `read.go`, `grep.go`, `edit.go`, `registry.go`, `*_test.go`

**Interfaces:**
- Consumes: `model.ToolSpec`.
- Produces (each tool satisfies `agent.Tool` from Task 9 structurally: `Spec() model.ToolSpec`, `Run(ctx context.Context, input json.RawMessage) (string, error)`):
  - `Resolve(root, p string) (string, error)` — joins relative paths to root, cleans, compares case-insensitively on Windows, resolves symlinks of the longest existing prefix; outside root → `ErrOutsideRoot`.
  - `Read{Root string}` — input `{"path":string,"offset"?:int,"limit"?:int}` (1-based line offset, default limit 400); output lines prefixed `N\t`.
  - `Grep{Root string}` — input `{"pattern":string,"path"?:string,"glob"?:string}`; Go `regexp`; skips `.git`, `.clicoder`, files with NUL in first 8KB; max 200 matches `path:line:text`.
  - `Edit{Root string}` — input `{"path":string,"old":string,"new":string}`; `old==""` creates a new file (error if exists); otherwise `old` must occur exactly once (`ErrNoMatch`, `ErrAmbiguous`); writes bytes unchanged elsewhere.
  - `Set{Read Read; Grep Grep; Edit Edit; Shell Shell}` (Shell added in Task 7); `NewSet(root string) Set`. `cmd` converts the fields to `[]agent.Tool` (tool must not import agent).
  - Input decoding with `json.Decoder.DisallowUnknownFields`; missing required field → `ErrBadInput`.
  - Descriptions ≤ 25 words; schemas have `additionalProperties:false` + `required`.

- [ ] **Step 1: Write failing tests** (all in `t.TempDir()`):
  - `TestResolveRejects` (Review Focus 3): `../x`, `..\\..\\x`, absolute path of another temp dir, `C:/Windows` → `ErrOutsideRoot`; `sub/../a.go` and upper-cased drive letter of root → OK.
  - `TestResolveSymlinkEscape`: symlink in root pointing outside → `ErrOutsideRoot` (skip if symlink creation not permitted).
  - `TestReadRange`: 10-line file, offset 3 limit 2 → `"3\tl3\n4\tl4\n"`.
  - `TestGrepFindsAndSkipsBinary`.
  - `TestEditExactlyOnce`: 0 matches → `ErrNoMatch`; 2 → `ErrAmbiguous`; 1 → replaced.
  - `TestEditPreservesCRLF` (Review Focus 4): file `a\r\nb\r\n`, old `a\r\nb`, new `x\r\ny` → file `x\r\ny\r\n`; old `a\nb` → `ErrNoMatch`.
  - `TestUnknownFieldRejected`: `{"path":"a","bogus":1}` → `ErrBadInput`.
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** → PASS + archcheck.
- [ ] **Step 5: Commit** `feat(tool): read, grep, edit with root guard`.

### Task 7: `internal/tool` — shell

**Files:**
- Create: `internal/tool/shell.go`, `internal/tool/shell_test.go`; Modify: `internal/tool/types.go`

**Interfaces:**
- Produces: `Shell{Root string; Timeout time.Duration}` (default 120s); input `{"command":string}`; output `exit N\n<combined output>` (output passed through `budget.Truncate` by the agent, not here); `ShellArgv(goos string, lookPath func(string) (string, error), cmd string) []string` — pure: windows → `pwsh -NoProfile -Command cmd` if found else `powershell.exe -NoProfile -Command cmd`; else `sh -c cmd`.
- Runs with `exec.CommandContext`, `Dir = Root`; context cancel kills the process.

- [ ] **Step 1: Write failing tests:** `TestShellArgv` (3 cases via fake `lookPath`); `TestShellRunsInRoot` (`echo hi` → contains `exit 0` and `hi`); `TestShellNonZeroExit`; `TestShellCancel`: long sleep command, cancel after 100ms → returns within 2s with `context.Canceled`.
- [ ] **Step 2–4:** Run FAIL → implement → PASS + archcheck.
- [ ] **Step 5: Commit** `feat(tool): shell tool with per-OS argv`.

### Task 8: `internal/llm` — Anthropic provider

**Files:**
- Create: `internal/llm/types.go`, `request.go`, `stream.go`, `anthropic.go`, `*_test.go`, `testdata/text.sse`, `testdata/tool_use.sse`, `testdata/refusal.sse`
- Modify: `go.mod` (`go get github.com/anthropics/anthropic-sdk-go/v2`)

**Interfaces:**
- Consumes: `model.Request`, `model.Response`, `model.Block`.
- Produces: `NewAnthropic(opts ...option.RequestOption) *Anthropic`; `(*Anthropic).Stream(ctx context.Context, req model.Request, onText func(string)) (model.Response, error)` — satisfies `agent.Provider`.
- Request mapping (pure func in `request.go`, returns the SDK beta params): beta `server-side-fallback-2026-07-01` + fallbacks `"default"`; thinking adaptive; `output_config.effort = req.Effort`; `max_tokens = req.MaxTokens`; tools sorted by name, `strict: true`, `eager_input_streaming: true`; system = one text block per `req.System` entry, `cache_control: ephemeral` on block index `StaticCount-1`; top-level automatic `cache_control`; assistant blocks sent from `Block.Raw` unchanged; user `tool_result` blocks from `ToolID/Text/IsError`.
- Response mapping: text deltas → `onText`; final blocks → `model.Block` with `Raw` = block's raw JSON; usage incl. `cache_read_input_tokens` / `cache_creation_input_tokens`; stop reason mapped; refusal → `StopRefusal` + category.
- Auth: SDK zero-arg resolution (`ant auth login` or `ANTHROPIC_API_KEY`).

- [ ] **Step 1: Write failing tests** with `httptest.Server` (`option.WithBaseURL`, dummy key) serving fixtures and capturing the request body:
  - `TestRequestShape`: captured JSON has tools in name order, each `strict:true`; `system[StaticCount-1].cache_control.type=="ephemeral"`; top-level `cache_control`; `thinking.type=="adaptive"`; `output_config.effort=="medium"`; `max_tokens==64000`; header `anthropic-beta` contains `server-side-fallback-2026-07-01`; `fallbacks=="default"`.
  - `TestAssistantRawResentVerbatim`: request message with `Raw` thinking block → captured body contains the exact raw bytes' fields (`signature":"abc"`).
  - `TestStreamText`: `text.sse` → `onText` chunks concatenate to fixture text; `Stop==StopEndTurn`; usage numbers from fixture.
  - `TestStreamToolUse`: `tool_use.sse` → block `BlockToolUse` with ID, name, input JSON; `Stop==StopToolUse`.
  - `TestStreamRefusal`: `refusal.sse` → `StopRefusal`, category set.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement** using the `claude-api` skill's Go docs for exact SDK names (beta messages streaming, fallbacks param, `RawJSON()` on blocks). Compile-fix; do not guess.
- [ ] **Step 4: Run** → PASS + archcheck (SDK import only here).
- [ ] **Step 5: Commit** `feat(llm): anthropic streaming provider with caching and fallback`.

### Task 9: `internal/agent` — loop, approval policy, minimal harness

**Files:**
- Create: `internal/harness/types.go`, `internal/harness/load.go`, `internal/harness/default/system.md`, `guardrails.md`, `tools.md`, `internal/harness/load_test.go`
- Create: `internal/agent/ports.go`, `types.go`, `errors.go`, `loop.go`, `step.go`, `policy.go`, `*_test.go`

**Interfaces:**
- Consumes: Tasks 3–8.
- Produces:
  - `harness.Harness{Sections []string; Hash string}`; `harness.Load() Harness` — embedded defaults only (Plan 2 adds layers); sections order system, guardrails, tools; `Hash` = hex SHA-256 of sections joined by `\x00`, first 12 chars shown in band.
  - `agent.Provider` — `Stream(ctx, model.Request, func(string)) (model.Response, error)`
  - `agent.Tool` — `Spec() model.ToolSpec`; `Run(ctx, json.RawMessage) (string, error)`
  - `agent.Approver` — `Approve(ctx context.Context, name string, input json.RawMessage) (bool, error)`
  - `agent.Sink` — `OnText(string)`; `OnTool(name string, input json.RawMessage)`
  - `agent.Config{Model, Effort string; Allow, Deny []string; Yes bool; MaxSteps int}` (MaxSteps default 50)
  - `agent.Agent{Cfg Config; Provider Provider; Tools []Tool; Approver Approver; Sink Sink; Log *session.Writer; Harness harness.Harness; History []model.Message}`
  - `(*Agent).Turn(ctx context.Context, text string) (TurnResult, error)`; `TurnResult{Text string; Stop model.StopReason; Usage model.Usage; Steps int; Tools int}`
  - `Match(pattern, cmd string) bool` — `*` matches any run of chars (including `/` and spaces), case-sensitive, whole-string.
  - `Decide(cfg Config, name string, input json.RawMessage) Decision` — pure; `Decision` enum `DecideRun`, `DecideAsk`, `DecideDeny`: non-`shell` → Run; shell matching Deny → Deny; `Yes` or matching Allow → Run; else Ask.
- Loop per step: build `model.Request` (System = harness sections, StaticCount = len, Tools specs, Messages = History, MaxTokens 64000) → log `RequestMeta` (PrefixHash = SHA-256 of system+tool specs) → `Provider.Stream` → append+log assistant message → on `StopToolUse` run tool calls concurrently (max 4), each: `Decide` → Ask via `Approver` → `Run` → `budget.Truncate(DefaultLimits)` → result block (`IsError` on error, deny "denied by policy", user no "denied by user", ctx cancelled "cancelled") → one user message with all results in call order, logged → next step. `StopEndTurn` → done; `StopRefusal` → done with `Text` "refused: <category>"; `StopMaxTokens` → done with note; `MaxSteps` reached → `ErrMaxSteps` after logging `TurnEnd`. Always log `TurnEnd`.
- `system.md` (own words, no Ponytail text copied): role line; ladder before writing code (needed at all? → already in codebase? → stdlib → platform feature → installed dep → one line? → minimal code + one small test when logic); never cut input validation at trust boundaries, data-loss handling, security; reply terse, no preamble or recap; end with one `Skipped/Risks:` line when something was skipped; edit with `edit`, never rewrite whole files. `guardrails.md`: no paths outside project, no secrets in output, no destructive git without asking. `tools.md`: grep before read; read with ranges; keep shell output small.

- [ ] **Step 1: Write failing tests** with fake Provider (scripted responses), fake tools, fake Approver, `session.Open(t.TempDir())`:
  - `TestMatch`: `go test *` matches `go test ./...`; not `go testx`; `*` matches anything.
  - `TestDecide`: deny beats yes; allow → Run; unknown shell → Ask; `read` → Run.
  - `TestTurnEndTurn`: one text response → `Text`, `Steps==1`, log has User, RequestMeta, Assistant, TurnEnd.
  - `TestTurnToolRoundTrip`: tool_use(read) then end_turn → second request's last message is user with one `BlockToolResult` for that ID; `Tools==1`.
  - `TestParallelResultsOneMessage`: two tool_use blocks → one user message, results in call order.
  - `TestDeniedByUser`: Approver false → result `IsError`, Text `denied by user`.
  - `TestCancelDuringTool` (Review Focus 1): tool blocks until ctx done; cancel → `Turn` returns `context.Canceled`; log ends with ToolResults (`cancelled`, IsError) then TurnEnd; `session.Derive` of the log yields valid alternation.
  - `TestRefusal`: `StopRefusal` → `Text` starts `refused:`.
  - `TestRequestIsAppendOnly`: across 3 steps, each request's Messages is a prefix-extension of the previous one (deep-equal on the shared prefix).
  - `TestHarnessHashStable`: `Load().Hash` equal across calls, length ≥ 12.
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** → PASS + archcheck.
- [ ] **Step 5: Commit** `feat(agent): tool loop with approval policy and minimal harness`.

### Task 10: `internal/ui` + `internal/config`

**Files:**
- Create: `internal/ui/types.go`, `band.go`, `printer.go`, `prompt.go`, `*_test.go`
- Create: `internal/config/types.go`, `load.go`, `load_test.go`

**Interfaces:**
- Produces:
  - `ui.BandData{Cost float64; Usage model.Usage; Tools int; Harness string}`; `ui.Band(b BandData) string` → `$0.012 · in 12.3k (cache 89%) · out 420 · 3 tool · harness a1b2c3` (in = Input+CacheRead+CacheWrite; k with one decimal ≥ 1000; cost 3 decimals; harness first 6 chars). Test status field arrives in Plan 3.
  - `ui.Printer{Out io.Writer}` — `OnText(string)`, `OnTool(name, input)` (prints `· name short-input` dimmed, input cut to 80 chars) — satisfies `agent.Sink`.
  - `ui.Prompter{In *bufio.Reader; Out io.Writer}` — `Approve(ctx, name, input) (bool, error)` prints command, reads `y`/`n` (default n) — satisfies `agent.Approver`; `ReadLine() (string, error)` for the REPL prompt `> `.
  - `config.Config{Model, Effort, Root, Resume string; Yes, Quiet bool; Allow, Deny []string}`; `config.Load(args []string, getenv func(string) string) (Config, error)` — flags `--model` (default `claude-opus-5-5`, env `CLICODER_MODEL`), `--effort` (`medium`; must be one of low|medium|high|xhigh|max), `--yes`, `--quiet`, `--resume <id>`, `--root` (default cwd). Defaults: Allow `go test *`, `go vet *`, `go build *`, `git status*`, `git diff*`, `git log*`; Deny `rm -rf *`, `Remove-Item * -Recurse*`, `git push*`, `git reset --hard*`, `format *`.

- [ ] **Step 1: Write failing tests:** `TestBand` (exact string for a fixed input, incl. `cache 90%`, `in 1.0k`); `TestBandZeroUsage` (no NaN: `cache 0%`); `TestPrompterDefaultNo` (input `\n` → false), `TestPrompterYes`; `TestConfigDefaults`; `TestConfigBadEffort` → error; `TestConfigEnvModel`.
- [ ] **Step 2–4:** FAIL → implement → PASS + archcheck.
- [ ] **Step 5: Commit** `feat(ui,config): band, printer, approval prompt, flags`.

### Task 11: `cmd/clicoder` — wiring, REPL, resume, Ctrl+C

**Files:**
- Modify: `cmd/clicoder/main.go`; Create: `cmd/clicoder/run.go`, `cmd/clicoder/run_test.go`

**Interfaces:**
- Consumes: everything above.
- Produces: binary behavior:
  - Starts REPL; each line → `agent.Turn`; after each turn prints `ui.Band` unless `--quiet`.
  - Session file `<root>/.clicoder/sessions/<id>.jsonl`; first event `KindStart`. `--resume <id>`: `session.Read` → `Derive` → `Agent.History`; appends to the same file.
  - Ctrl+C during a turn cancels only that turn (per-turn `context.WithCancel` + `signal.NotifyContext`); Ctrl+C or EOF at the prompt exits 0 after `Flush`.
  - `run(ctx context.Context, cfg config.Config, in io.Reader, out io.Writer, p agent.Provider) error` — testable without network.

- [ ] **Step 1: Write failing test** `TestRunOneTurnAndResume`: fake provider answers "ok"; input `hi\n` then EOF → output contains `ok` and `$`; a session file exists; second `run` with `Resume` = that id and input `again\n` → provider's request Messages starts with the first turn's user+assistant messages.
- [ ] **Step 2–4:** FAIL → implement → PASS + archcheck.
- [ ] **Step 5: Verify startup + manual run:**
  - `CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o bin/clicoder.exe ./cmd/clicoder`
  - `Measure-Command { echo "" | bin\clicoder.exe --quiet }` → < 20ms target (record the number; report if missed).
  - With credentials (`ant auth login` or `ANTHROPIC_API_KEY`): ask "list the Go files in internal/model" → grep/read tool runs, answer streams, band shows `cache` > 0% on the second turn.
- [ ] **Step 6: Run full check:** `go vet ./... && go test ./... && golangci-lint run && go run ./tools/archcheck ./...` → all pass.
- [ ] **Step 7: Commit** `feat(cmd): REPL with resume, cancel and band`.

---

## Later plans (not in this plan)

- **Plan 2 — Harness:** layers (embedded < `~/.clicoder/harness` < `.clicoder/harness`), `harness.json` (allow/deny/test patterns move here from config), `lessons.md` (≤ 60 lines), skills index + `skill` tool, profiles, env info as mid-conversation `role:"system"` message, compaction (new conversation from summary, `KindCompaction`), prefix-hash change warning in band, `task_budget`.
- **Plan 3 — Hooks + subagents:** bus with `pre-step`, `pre-request`, `pre-tool`, `post-tool`, `turn-end`; external hooks `.clicoder/hooks.json` (exit 0/2/other, 10s timeout); approval via `pre-tool`; `task(profile, prompt)` subagent tool, child logs + `KindSubagentLink`; test ✓/✗ in band.
- **Plan 4 — Evolve:** git HEAD + patch (≤ 1MB) in `Start`; reflect → probe in worktree (k=2, 200k budget) → compare first turn → adopt with confirm, `history/<hash>`, lessons, `--rollback`, `--global`.
