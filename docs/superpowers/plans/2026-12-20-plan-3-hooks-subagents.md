# Plan 3 — Hooks, Subagents, Test Status Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Users can hook five agent events with Go plugins or shell commands (`.clicoder/hooks.json`, Claude Code exit-code convention). The model can hand a self-contained job to a subagent with `task(profile, prompt)` and get back only its final reply. The band shows whether the last test command passed.

**Architecture:**
- New package `internal/hook` holds the event bus (`Bus.On`/`Bus.Fire`, handlers in registration order) and the external-hook runner. The runner execs commands through a function injected from `cmd`, so `hook` never imports `tool`.
- `agent` fires the five events. Approval stays inside `agent` and runs after the `pre-tool` hooks, so a hook can block a call but never approve one.
- Subagents run in-process through `agent.Task`, a `Tool` that builds a child `Agent` from a harness profile.
- Each child gets its own session log, and the parent logs a link to it.
- Test status comes from `shell` runs whose command matches `harness.json` `test` patterns.

**Tech Stack:** Go 1.25 stdlib. `github.com/anthropics/anthropic-sdk-go/v2` v2.25.0, only inside `internal/llm` (no change in this plan).

**Spec:** `docs/superpowers/specs/2026-12-19-harness-design.md`. Binding sections: §5.2 (profiles), §6 (`subagent/link`, `turn/end` test), §7 (hooks), §10 (subagents), §11 (band test ✓/✗), §12a (shell, test pattern matching), §12b (approval via `pre-tool`), §12c (effort low for subagents), §13. Plan 2: `docs/superpowers/plans/2026-12-20-plan-2-harness-cache.md` (merged to `main`). Rules: `CLAUDE.md`, `.claude/rules/*.md`.

## Global Constraints

- All Plan 1 and Plan 2 Global Constraints still hold:
  - file layout;
  - size limits (file 250, func 50, params 4, nesting 3, line 120, gocognit 15);
  - import direction `cmd -> evolve -> agent -> {llm, tool, budget, ui, config, session, hook, harness} -> model`;
  - append-only log;
  - pinned session prefix.
- `hook` imports only `model` and the standard library. It never imports `tool`, `agent` or `session`.
- Persisted enums (`EventKind`, `model.TestStatus`): append new values at the end, never reorder; run `go generate ./...` after.
- Event names, fixed: `pre-step`, `pre-request`, `pre-tool`, `post-tool`, `turn-end`.
- Exit codes for an external hook:
  - Exit 0: continue.
  - Exit 2: block; stderr (trimmed, capped at 4 KiB) is the reason.
  - Any other exit, a timeout, or a start failure: warn the user and continue.
  - Default timeout 10 s, allowed range 1–600 s.
  - Hook commands run in the project root through the same shell as the `shell` tool (§12a).
- Hook stdin is one JSON object. Keys follow Claude Code's naming:
  - On every event: `hook_event_name`, `session_id`, `cwd`.
  - `pre-step`: `step`.
  - `pre-request`: `step`, `model`, `messages` (count), `prefix_hash`.
  - `pre-tool`: `tool_name`, `tool_input`.
  - `post-tool`: `tool_name`, `tool_input`, `tool_response`, `is_error`.
  - `turn-end`: `status`, `steps`, `test` (`"pass"`, `"fail"` or absent), `usage`.
- What a block does on each event:
  - `pre-step` / `pre-request`: end the turn with `ErrBlocked`.
  - `pre-tool`: the call is not run; its `tool_result` is an error, `blocked by hook: <reason>`.
  - `post-tool`: `\n[hook] <reason>` is appended to the tool result text.
  - `turn-end` after a normal `end_turn` reply: `[turn-end hook] <reason>` is logged as a user message and the turn continues, at most 3 times per turn. On any other ending the block is ignored.
- Hooks never edit a logged message. Anything a hook makes the model see is logged first.
- Profiles:
  - Stored as `profiles/<name>.json`, one file per profile; a later layer overrides an earlier one per file.
  - Names match `^[a-z0-9][a-z0-9-]*$`.
  - Keys: `tools`, `prompt`, `model`, `effort`, `taskBudget`, `maxSteps`.
  - Default model: the parent's. Default effort: `low` (§13, §12c). Default `maxSteps`: 30.
- The subagent's reply is the only thing the parent sees. A child never has the `task` tool, so nesting stops at one level.
- Test patterns: `harness.json` `test` (list), matched with `agent.Match` on the raw command string (§12a). Exit code 0 means pass, anything else means fail.

## Rulings made while planning

- **Project hooks need trust.** `~/.clicoder/hooks.json` always runs. `<root>/.clicoder/hooks.json` runs only when its SHA-256 is recorded for that root in `~/.clicoder/trusted-hooks.json`, which `clicoder --trust-hooks` writes. An untrusted or changed project file is skipped with a warning that names the flag. Why: a cloned repo would otherwise run a command on the first `pre-step`, before any approval (the same reasoning as project `allow` in Plan 2). Cost if wrong: one extra flag the first time and after each edit.
- **Hooks can block, never approve.** The shell approval policy runs after every `pre-tool` handler, on the input as handlers left it. §12b asks for approval through `pre-tool`; it becomes the last `pre-tool` step, built into `agent`, so no wiring can skip it. Cost if wrong: a hook cannot whitelist a command; use `allow` in `~/.clicoder/harness/harness.json`.
- **Only Go plugins may change a payload, and only `tool_input` on `pre-tool`.** External hooks talk through exit codes alone; stdout is ignored (YAGNI). The tool's logged `tool_use` keeps the model's input. The logged result is the result of the changed input.
- **`turn-end` block continues the turn**, like Claude Code's Stop hook, capped at 3 times per turn so a hook that always exits 2 cannot loop forever.
- **Profiles are read from today's harness, not pinned.** A child is a new session each time. The `task` tool's spec, including the profile enum, is pinned with the parent's tools. A call that names a profile that has since been removed gets an error result.
- **A profile's tools are narrowed to the parent's tools.** A tool the parent session lacks is dropped, so a project profile cannot add `shell`. If no tool remains, the call is an error.
- **Child cost counts in the band; child tokens do not.** `TurnResult.SubCost` (priced at the child's model) is added to the band's `$`. The `in`, `out` and cache figures stay the parent's own, so the cache ratio keeps its meaning. The child's output tokens go into the parent's `spent`, which reduces the `task_budget` remaining that is sent (§10: the child's budget counts against the parent's turn).
- **Child text is not streamed.** The user sees the child's tool lines, prefixed `task › `, and the parent's reply.
- **Embedded profile `explore`:** tools `read`, `grep`, `skill`; effort `low`; `maxSteps` 30. `"task"` is added to the default tools. The `task` tool is dropped when there are no profiles, as `skill` is dropped when there are no skills.

## Review Focus

1. A cloned repo with `.clicoder/hooks.json` on `pre-step`:
   - The command does not run until `--trust-hooks`, and a warning names the file and the flag.
   - Editing the file after trusting it makes it untrusted again.
   - Tests: Task 3 (`TestProjectHooksNeedTrust`) and Task 7 (`TestUntrustedProjectHookSkipped`).
2. A hook command that hangs, a missing executable, or one that prints megabytes to stderr:
   - The turn continues after the timeout with one warning.
   - A block reason sent to the model is at most 4 KiB.
   - Tests: Task 3 (`TestRunnerTimeoutWarns`, `TestRunnerReasonCapped`).
3. A `turn-end` hook that always exits 2: the turn ends after 3 continues, and the history ends with an assistant message. Test: Task 5 (`TestTurnEndBlockCapped`).
4. Ctrl+C while a subagent runs:
   - The parent's `task` result is `cancelled`, and the parent's history derives from its log.
   - The child log is closed, with a `turn-end` status `cancelled`.
   - Test: Task 6 (`TestTaskCancelled`).
5. A project profile listing `shell` when the parent session has no `shell`, or a child calling `task`: the child's tool list has neither. Test: Task 6 (`TestTaskNarrowsTools`).

---

### Task 1: Shared DTOs and session events

**Files:**
- Modify: `internal/model/enums.go`, `internal/model/types.go`; Test: `internal/model/enums_test.go`
- Modify: `internal/session/enums.go`, `internal/session/types.go`; Test: `internal/session/session_test.go`

**Interfaces:**
- Produces:
  - `model.TestStatus` enum `TestNone, TestPass, TestFail` (new `//go:generate stringer -type=TestStatus`).
  - `model.Command{Dir, Line string; Stdin []byte; Timeout time.Duration; SplitStderr bool}`.
  - `model.CommandResult{Code int; Output, Stderr string; TimedOut bool}`. `Output` is stdout, or stdout and stderr combined when `SplitStderr` is false.
  - `session.KindSubagent` (appended after `KindCompaction`).
  - `Event.Link *Link` with `Link{ID, Profile string}` (json `link`, `id`, `profile`).
  - `Start` gets `Parent string` (`json:"parent,omitempty"`) and `Profile string` (`json:"profile,omitempty"`).
  - `TurnEnd` gets `Test model.TestStatus` (`json:"test,omitempty"`).

- [ ] **Step 1: Write the failing tests**
  - `TestTestStatusString`: `model.TestPass.String() == "TestPass"`.
  - `TestDeriveSkipsSubagentLink`: `Derive([user q, {Kind: KindSubagent, Link: &Link{ID: "c1", Profile: "explore"}}, assistant a])` has 2 messages, and `LoggedCount` is 2.
  - `TestTurnEndTestRoundTrip`: an event with `Turn: &TurnEnd{Test: model.TestFail}` written and read back through `Writer`/`Read` keeps `TestFail`.
- [ ] **Step 2: Run** `go test ./internal/model/ ./internal/session/`. Expected: build failure on the undefined names.
- [ ] **Step 3: Add the types and enum values above; run** `go generate ./...`.
- [ ] **Step 4: Run** `go test ./internal/model/ ./internal/session/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(model,session): test status, command DTOs, subagent link event`

### Task 2: `tool.Exec` — one way to run a command

**Files:**
- Create: `internal/tool/exec.go`, `internal/tool/exec_test.go`
- Modify: `internal/tool/shell.go`

**Interfaces:**
- Consumes: `model.Command`, `model.CommandResult` (Task 1).
- Produces: `tool.Exec(ctx context.Context, c model.Command) (model.CommandResult, error)`.
  - Runs `ShellArgv(runtime.GOOS, exec.LookPath, c.Line)` in `c.Dir`, with stdin from `c.Stdin`.
  - Kills the process tree on timeout or cancel (`killTree`) and caps output with `capBuffer`.
  - Cancellation returns the context error. A timeout returns `TimedOut: true`, a nil error, and the output so far.
  - `Shell.Run` keeps its exact output format (`exit N\n…`, `[timed out after …]`), now on top of `Exec`.

- [ ] **Step 1: Write the failing tests** (in `exec_test.go`, using `t.TempDir()`):
  - `TestExecStdin`: Line `$input | Write-Output` on Windows, `cat` elsewhere; Stdin `hello`. Expect Code 0 and Output containing `hello`.
  - `TestExecSplitStderr`: a command that writes `out` to stdout and `err` to stderr, with `SplitStderr: true`. Expect Output to contain `out` and not `err`, and Stderr to contain `err`.
  - `TestExecExitCode`: `exit 3`. Expect Code 3 and a nil error.
  - `TestExecTimeout`: `Timeout: 200*time.Millisecond`, a command that sleeps 5 s. Expect `TimedOut: true` within 3 s.
- [ ] **Step 2: Run** `go test ./internal/tool/ -run Exec`. Expected: FAIL (undefined `Exec`).
- [ ] **Step 3: Implement `Exec`; rewrite `Shell.Run` on top of it.**
- [ ] **Step 4: Run** `go test ./internal/tool/`. Expected: PASS; every existing shell test is unchanged and passing.
- [ ] **Step 5: Commit** `refactor(tool): Exec runs commands for the shell tool and hooks`

### Task 3: `internal/hook` — bus, external runner, hooks.json with trust

**Files:**
- Create: `internal/hook/enums.go`, `types.go`, `errors.go`, `bus.go`, `runner.go`, `load.go`, and tests `bus_test.go`, `runner_test.go`, `load_test.go`. Follow the `new-package` skill.

**Interfaces:**
- Consumes: `model.Command`, `model.CommandResult`, `model.Usage`.
- Produces:
  - `hook.Name` enum `PreStep, PreRequest, PreTool, PostTool, TurnEnd`.
  - `func (n Name) Event() string` returns `"pre-step"` and so on.
  - `func ParseName(s string) (Name, bool)`.
  - `hook.Payload` (json keys exactly as in Global Constraints):
    `Event string; Session string; Cwd string; Step int; Model string; Messages int; PrefixHash string;`
    `Tool string; Input json.RawMessage; Output string; IsError bool; Status string; Steps int; Test string; Usage *model.Usage`.
  - `hook.Result{Block bool; Reason string; Input json.RawMessage}`. A nil `Input` means unchanged.
  - `hook.Handler func(ctx context.Context, p Payload) Result`.
  - `hook.Bus` (zero value usable, nil-safe):
    - `On(n Name, h Handler)`.
    - `Fire(ctx context.Context, n Name, p Payload) Result` runs the handlers in order. A non-nil `Result.Input` replaces `p.Input` for the handlers after it. It stops at the first `Block`. The returned `Input` is the final input.
  - `hook.Spec{Event, Match, Command string; Timeout int}` (json `event`, `match`, `command`, `timeout`).
    - `match` is a `path.Match` glob on the tool name, used for `pre-tool`/`post-tool` only. Empty matches all.
  - `hook.Runner{Exec func(context.Context, model.Command) (model.CommandResult, error); Dir string; Warn func(string)}`.
    - `func (r Runner) Handler(s Spec) Handler`.
    - `func (r Runner) Register(b *Bus, specs []Spec)`.
  - `hook.Load(home, root string) (specs []Spec, warnings []string, err error)` reads `home/.clicoder/hooks.json`, then `root/.clicoder/hooks.json` when trusted.
    - File format: `{"hooks":[Spec…]}`.
    - A missing file is fine.
    - A bad event name, an empty command, or a timeout outside 0..600 → `ErrBadHooks` naming the file.
  - `hook.Trust(home, root string) error` records `sha256(project hooks.json)` under the absolute root in `home/.clicoder/trusted-hooks.json`.
  - `hook.ErrBadHooks`, `hook.ErrNoHome` (Trust with `home == ""`).

- [ ] **Step 1: Write the failing tests**
  - `TestBusOrderAndBlock`: three handlers; the 2nd blocks. Only the 1st and 2nd run, and the result is `Block` with the 2nd's reason.
  - `TestBusInputReplace`: handler 1 returns `Input: {"command":"b"}`. Handler 2 sees `"b"`, and `Fire` returns that input.
  - `TestBusNil`: `(*Bus)(nil).Fire(...)` returns a zero `Result`.
  - `TestPayloadJSON`: a pre-tool payload marshals to exactly the keys `hook_event_name`, `session_id`, `cwd`, `tool_name`, `tool_input` (no empty keys).
  - `TestRunnerExitCodes`, table with a fake `Exec`:
    - code 0 → no block, no warning;
    - code 2 with stderr ` no \n` → `Block`, reason `no`;
    - code 1 → no block, one warning containing `exit 1`;
    - Exec error → no block, one warning.
  - `TestRunnerStdinIsPayload`: the fake `Exec` receives JSON whose `hook_event_name` is `pre-tool`, and `Dir == r.Dir`.
  - `TestRunnerMatch`: Spec `{Event:"pre-tool", Match:"sh*"}` runs for tool `shell` and not for `read`. A `pre-step` spec with `Match:"x"` still runs.
  - `TestRunnerTimeoutWarns`: `Timeout: 1`. The fake `Exec` receives `Timeout == time.Second`. A result with `TimedOut` gives a warning and no block. A Spec with timeout 0 is sent as 10 s.
  - `TestRunnerReasonCapped`: 1 MiB of stderr with exit 2 gives a reason of at most 4096 bytes.
  - `TestProjectHooksNeedTrust`:
    - A project hooks.json is skipped with a warning containing `--trust-hooks`.
    - After `Trust(home, root)`, `Load` returns its spec.
    - After the file is edited, it is skipped again.
  - `TestHooksValidation`: event `pre-tools` → `ErrBadHooks`, and the message contains the file path.
- [ ] **Step 2: Run** `go test ./internal/hook/`. Expected: build failure on the undefined names.
- [ ] **Step 3: Implement.** The runner marshals the payload, calls `Exec` with `SplitStderr: true`, and maps the result per Global Constraints. The trust key is `filepath.Clean(abs root)`.
- [ ] **Step 4: Run** `go test ./internal/hook/ && go run ./tools/archcheck ./...`. Expected: PASS; archcheck OK (`hook` imports only `model`).
- [ ] **Step 5: Commit** `feat(hook): event bus, external hooks over stdio, trusted project hooks`

### Task 4: Harness — test patterns and profiles

**Files:**
- Modify: `internal/harness/types.go`, `layers.go`, `load.go`, `default/harness.json`
- Create: `internal/harness/profiles.go`, `default/profiles/explore.json`; Test: `internal/harness/profiles_test.go`

**Interfaces:**
- Produces:
  - `Settings.Test []string` (json `test`).
  - `harness.Profile{Tools []string; Prompt, Model, Effort string; TaskBudget, MaxSteps int}` (json keys as named).
  - `Harness.Profiles map[string]Profile`. After loading, `Effort` defaults to `low` and `MaxSteps` to 30.
  - `func (h Harness) ProfilePrefix(p Profile, tools []model.ToolSpec) model.Prefix`. It is `h.Prefix(tools)` with `p.Prompt` (when non-empty) appended as the last dynamic section.
  - The hash covers the profiles (sorted by name, as JSON).
  - Default `harness.json`:
    - `tools` adds `"task"`.
    - `test`: `["go test*","go vet*","npm test*","npm run test*","pnpm test*","yarn test*","cargo test*","pytest*","python -m pytest*","dotnet test*","mvn test*","gradle test*","make test*"]`.
  - `default/profiles/explore.json`: `{"tools":["read","grep","skill"],"effort":"low","maxSteps":30,"prompt":"You are a subagent. Do only the task you are given, with the tools you have. Reply with what the caller needs: facts with file:line, no preamble, under 200 words unless asked for more."}`.

- [ ] **Step 1: Write the failing tests**
  - `TestProfilesLayered`: an embedded `explore` exists. A project `profiles/explore.json` with `{"maxSteps":5}` replaces the whole file, so `Tools` is nil and `Effort` is the default `low`.
  - `TestProfileValidation`, table; each case is an error naming `<layer> profiles/<file>`:
    - effort `fast`;
    - `taskBudget` 100;
    - `maxSteps` -1;
    - file `Bad_Name.json` (skipped with a warning, not an error, as for skills).
  - `TestProfilePrefix`: `ProfilePrefix(Profile{Prompt: "P"}, tools)` has `System` equal to `h.Prefix(tools).System` plus `"P"`, and the same `StaticCount`.
  - `TestHashCoversProfiles`: changing a profile's prompt changes `Hash`.
  - `TestDefaultTestPatterns`: the embedded `Settings.Test` contains `go test*`.
- [ ] **Step 2: Run** `go test ./internal/harness/`. Expected: FAIL.
- [ ] **Step 3: Implement.** `loadProfiles` follows `loadSkills`: per layer, through `l.FS`, so project links stay refused. A project `test` list is allowed (display only).
- [ ] **Step 4: Run** `go test ./internal/harness/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(harness): profiles and test patterns`

### Task 5: Agent fires hooks; test status

**Files:**
- Modify: `internal/agent/types.go`, `errors.go`, `loop.go`, `step.go`, `close.go`
- Create: `internal/agent/hooks.go`, `internal/agent/hooks_test.go`

**Interfaces:**
- Consumes: `hook.Bus`, `hook.Payload`, `hook.Name*` (Task 3); `model.TestStatus` (Task 1).
- Produces:
  - `Agent.Hooks *hook.Bus` (nil = none), `Agent.SessionID string`, `Agent.Cwd string`.
  - `Config.Test []string`.
  - `TurnResult.Test model.TestStatus`: the last matching test run of the turn.
  - `ErrBlocked = errors.New("blocked by hook")`, wrapped as `fmt.Errorf("%w: %s", ErrBlocked, reason)`.
  - `TurnEnd.Test` is logged.
  - `const maxTurnEndBlocks = 3`.
- Fire points:
  - `pre-step` at the top of each loop iteration.
  - `pre-request` in `step` just before `Provider.Stream`.
  - `pre-tool` in `runOne` before `Decide`. Policy and approval use the returned input.
  - `post-tool` in `runOne` after the tool ran and before truncation.
  - `turn-end` once per turn end: before `endTurn` logs `TurnEnd`, and at a normal `end_turn` reply, where a block continues the turn.

- [ ] **Step 1: Write the failing tests** (fake provider and tools from `loop_test.go`; handlers are Go funcs on a `hook.Bus`):
  - `TestPreToolBlock`: the handler blocks `shell` with reason `nope`. The tool does not run, and the logged result is an error with text `blocked by hook: nope`.
  - `TestPreToolInputThenPolicy`: the handler rewrites `{"command":"git status"}` into `{"command":"rm -rf x"}`. The policy denies (`denied by policy`). Approval and policy see the rewritten input.
  - `TestPostToolBlockAppends`: the result text ends with `\n[hook] check failed`.
  - `TestPreStepBlockEndsTurn`: `Turn` returns an error matching `ErrBlocked`. No request is sent, and the history ends with an assistant `[no reply: …]` note.
  - `TestTurnEndBlockCapped`: the handler always blocks.
    - The provider is asked 4 times (1 + 3 continues).
    - There are 3 user messages `[turn-end hook] …`.
    - The history ends with an assistant message.
    - `Derive(log)` equals `History`.
  - `TestTurnEndPayload`: the handler sees `Status "done"`, `Steps 1`, `Test "pass"` after a matching test run.
  - `TestTestStatus`, table with `Config.Test = ["go test*"]` and fake shell output:
    - `exit 0\nok` → `TestPass`;
    - `exit 1\nFAIL` → `TestFail`;
    - `go build` → `TestNone`;
    - two runs, fail then pass → `TestPass`.
    - The logged `TurnEnd.Test` matches each case.
- [ ] **Step 2: Run** `go test ./internal/agent/`. Expected: FAIL.
- [ ] **Step 3: Implement** in `hooks.go`: `payload(n hook.Name) hook.Payload` (common fields) and one small helper per fire point. Test status is parsed from the shell output's first line, `exit N`, before truncation.
- [ ] **Step 4: Run** `go test ./internal/agent/`. Expected: PASS (all earlier agent tests too).
- [ ] **Step 5: Commit** `feat(agent): fire hook events; track test status`

### Task 6: Subagents — the `task` tool

**Files:**
- Create: `internal/agent/task.go`, `internal/agent/task_test.go`
- Modify: `internal/agent/types.go`, `loop.go` (fold child usage into the turn)

**Interfaces:**
- Consumes: `harness.Harness.ProfilePrefix`, `harness.Profile` (Task 4); `session.Link`, `session.Start.Parent/Profile` (Task 1); `budget.Cost`.
- Produces:
  - `agent.Task{Parent *Agent; Harness harness.Harness; Open func(st session.Start) (*session.Writer, string, error); Sink Sink}` (in `types.go`).
  - `func (t *Task) Spec() model.ToolSpec`:
    - Name `task`.
    - Description `Run a subagent with a profile on a self-contained job; returns only its final reply.`
    - Schema `{profile: string enum <sorted profile names>, prompt: string}`, both required, `additionalProperties:false`.
  - `func (t *Task) Run(ctx context.Context, input json.RawMessage) (string, error)` builds the child and runs it:
    - Tools: `Select(parent.Tools ∩ profile.Tools, minus "task")`.
    - Config: the parent's `Cfg` with the profile's `Model`/`Effort`/`TaskBudget`/`MaxSteps` when set.
    - Prefix: `ProfilePrefix`.
    - Shared with the parent: `Provider`, `Approver`, `Hooks`, `Env`, `Window`.
    - `Sink`: `t.Sink`, wrapped to drop text and prefix tool names with `task › `.
    - It logs `KindSubagent{Link{ID, Profile}}` in the parent's log before the child starts.
    - It runs `child.Turn(ctx, prompt)`, then closes the child's log.
    - It adds the child's usage cost to the parent through `Parent.addSub(model string, u model.Usage)`.
    - It returns the child's final text. An unknown profile, no tools, or a child error is returned as an error, which becomes an error `tool_result`.
  - `TurnResult.SubCost float64`. The child's `Usage.Output` is added to the parent's `spent`.

- [ ] **Step 1: Write the failing tests** (the fake provider serves the child's reply; `Open` writes to `t.TempDir()`):
  - `TestTaskReturnsFinalReply`:
    - The parent calls `task{explore, "find X"}`, and the child replies `found at a.go:3`.
    - The parent's tool result is exactly that text.
    - The parent log has one `KindSubagent` with the child id, and the child log's `Start` has `Parent` = the parent's id and `Profile` = `explore`.
    - Neither history contains the other's messages.
  - `TestTaskNarrowsTools`:
    - The parent's tools are `read`, `task`. The profile tools are `read`, `shell`, `task`.
    - The child's request `Tools` names are exactly `[read]`.
    - With profile tools `[shell]` the result is an error.
  - `TestTaskUnknownProfile`: an error result naming the profile.
  - `TestTaskCostCounts`:
    - The child's usage is `{Output: 100}` on a known model.
    - The parent's `TurnResult.SubCost > 0`, and the parent's `Usage` excludes the child's tokens.
    - With `TaskBudget` 50000, the parent's next request has `TaskRemaining == 50000 - 100`.
  - `TestTaskCancelled`:
    - The context is cancelled while the child streams.
    - The parent's result is `cancelled`.
    - The child log ends with a `KindTurnEnd` status `cancelled`.
    - `Derive(parent log)` equals the parent's `History`.
  - `TestTaskSpecEnum`: the profile enum in the schema is sorted, and the description is ≤ 25 words.
- [ ] **Step 2: Run** `go test ./internal/agent/ -run Task`. Expected: FAIL.
- [ ] **Step 3: Implement.** `task` is not read-only, so batches with it run in order, and child approvals never interleave with the parent's.
- [ ] **Step 4: Run** `go test ./internal/agent/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(agent): task tool runs a profile subagent in-process`

### Task 7: Band, flags and wiring

**Files:**
- Modify: `internal/ui/types.go`, `internal/ui/band.go`; Test: `internal/ui/ui_test.go`
- Modify: `internal/config/types.go`, `internal/config/load.go`; Test: `internal/config/load_test.go`
- Modify: `cmd/clicoder/run.go`, `prefix.go`, `repl.go`, `types.go`; Create: `cmd/clicoder/hooks.go`; Test: `cmd/clicoder/hooks_test.go`
- Modify: `CLAUDE.md` (status line: "Plans 1–3 built; Plan 4 (evolve) next")

**Interfaces:**
- Consumes: everything above.
- Produces:
  - `ui.BandData.Test model.TestStatus`. The band renders `· test ✓` / `· test ✗` before `· harness`, and nothing for `TestNone`.
  - The band's cost = `budget.Cost(model, res.Usage) + res.SubCost`.
  - Flag `--trust-hooks` → `Config.TrustHooks bool`. It trusts the current project hooks.json, then runs normally.
  - Wiring in `cmd`:
    - `hook.Trust` when the flag is set, then `hook.Load(cfg.Home, cfg.Root)`.
    - Each warning is printed as `warning: …`.
    - `hook.Runner{Exec: tool.Exec, Dir: cfg.Root, Warn: print "warning: hook …"}.Register(bus, specs)`.
    - The `Agent` gets `Hooks`, `SessionID`, `Cwd`, and `Config.Test` from the harness.
    - In `pin`, `task` joins the tool set when `h.Profiles` is non-empty, as a `*agent.Task` whose `Parent` is set after the agent is built.
    - `Open` creates `.clicoder/sessions/<new id>.jsonl` and logs its `Start`.

- [ ] **Step 1: Write the failing tests**
  - `TestBandTest` (ui): `TestPass` → contains `test ✓`; `TestFail` → `test ✗`; `TestNone` → no `test`.
  - `TestTrustHooksFlag` (config): `--trust-hooks` sets `TrustHooks`.
  - `TestUntrustedProjectHookSkipped` (cmd):
    - A project hooks.json on `pre-step` with a command that writes a marker file.
    - One turn with the fake provider: no marker file, and the output contains `--trust-hooks`.
    - With `TrustHooks: true`, the marker exists.
  - `TestHookBlocksShell` (cmd): a trusted `pre-tool` hook, `match:"shell"`, command `exit 2`. The fake model calls `shell`, and the logged result starts with `blocked by hook`.
  - `TestTaskWiredWhenProfiles` (cmd):
    - A fresh session's pinned tools include `task`.
    - A model call to `task{explore,…}` leaves a second session file whose `Start.Parent` is the first session's id.
- [ ] **Step 2: Run** `go test ./internal/ui/ ./internal/config/ ./cmd/...`. Expected: FAIL.
- [ ] **Step 3: Implement.** Keep `run.go` ≤ 250 lines: hook wiring goes in `cmd/clicoder/hooks.go`.
- [ ] **Step 4: Run the full gate:** `golangci-lint fmt ./... && go generate ./... && go vet ./... && go test ./... && golangci-lint run && go run ./tools/archcheck ./...`. Expected: all pass, 0 issues, archcheck OK.
- [ ] **Step 5: Smoke test:**
  - `go install -trimpath -ldflags "-s -w" ./cmd/clicoder`.
  - In a scratch dir, `echo "" | clicoder --quiet --root <dir>` exits 0.
  - The session log's first line has `"task"` among the prefix tools.
- [ ] **Step 6: Commit** `feat(cmd,ui,config): wire hooks, trusted project hooks, task tool, test status in band`
