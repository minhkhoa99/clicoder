# Plan 2 — Layered Harness + Prompt Cache Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The harness becomes user-editable data in three layers, each session pins the exact prompt it started with, the request carries two cache breakpoints, changing facts (date, cwd, branch) go in as mid-conversation `role:"system"` messages, long conversations compact into a fresh one from a summary, and an optional `task_budget` is honored.

**Architecture:** `harness` assembles layers (embedded < `~/.clicoder/harness` < `.clicoder/harness`) from `fs.FS` values: pure apart from the reads. The session's fixed prefix (system sections, cache split, tool specs) becomes a shared DTO `model.Prefix`, logged in `session.Start` and replayed on resume, so a harness edit never rewrites a live conversation (preserved thinking would reject it). `agent` builds requests from the pinned prefix, appends env messages and runs compaction; `llm` maps the new role and breakpoints to the SDK.

**Tech Stack:** Go 1.25 stdlib, `github.com/anthropics/anthropic-sdk-go/v2` v2.25.0 (only in `internal/llm`).

**Spec:** `docs/superpowers/specs/2026-12-19-harness-design.md` (§5, §8, §9, §11, §12a–§12c, §13). Plan 1: `docs/superpowers/plans/2026-12-19-plan-1-foundation-base-agent.md` (merged to `main`). Rules: `CLAUDE.md`, `.claude/rules/*.md`.

## Global Constraints

- All Plan 1 Global Constraints still hold (file layout, size limits, import direction, append-only log, SDK only in `internal/llm`).
- Enums persisted in logs (`Role`, `EventKind`): append new values at the end, never reorder; run `go generate ./...` after.
- Layer order: embedded < `~/.clicoder/harness/` < `<root>/.clicoder/harness/`; a later layer overrides an earlier one per file; `harness.json` merges per top-level key.
- Request order: tools (sorted) → `system.md`, `guardrails.md`, `tools.md` (**breakpoint 1**) → lessons + skills index (**breakpoint 2**) → history (top-level automatic cache). At most 4 breakpoints in total.
- `lessons.md`: at most 60 lines are sent (the last 60 non-empty lines).
- Skills: only `name: one-line description` goes into the prompt; the body is returned by the `skill` tool.
- Changing facts go in a `role:"system"` message appended right after the turn's user message, never into top-level `system`. Models without that role get the same text as a `<system-reminder>` text block at the end of the preceding user message.
- Compaction: when the last request's input (Input + CacheRead + CacheWrite) is over 70% of the model's context window, the next turn starts a new conversation from a summary. The old history is never edited; the log gets a compaction event.
- `task_budget`: off by default (the API docs say not to guess the value). `harness.json` `taskBudget` is 0 (off) or ≥ 20000. When set: `output_config.task_budget {type:"tokens", total}` + beta `task-budgets-2026-03-13`.
- Context windows embedded per model (`claude-opus-5-5`, `claude-sonnet-5-5`, `claude-haiku-5-5`: 1,000,000), unknown model 200,000; `harness.json` `contextWindow` overrides.
- SDK names verified against v2.25.0: `BetaMessageParam{OfSystem: &BetaSystemMessageParam{Content: []BetaSystemMessageParamContentUnion{{OfText: &BetaTextBlockParam{...}}}}}`, `BetaOutputConfigParam.TaskBudget` (`BetaTokenTaskBudgetParam{Total}`), `AnthropicBetaTaskBudgets2026_03_13`.

## Rulings made while planning

- **The session pins its prefix.** `session.Start` logs system sections, cache split, tool specs and the task budget. On resume they are replayed from the log, not rebuilt from today's harness. Why: a changed system prompt or tool list in a live conversation is an edit that preserved thinking rejects (400) and that misses the cache. Harness changes apply to new sessions. Cost if wrong: a user who edits `lessons.md` must start a new session to see it.
- **Project-layer `allow` is ignored, with a warning.** A cloned repo's `.clicoder/harness/harness.json` could otherwise auto-run any shell command. `deny` is the union of all layers, so it can only grow. Cost if wrong: per-project allow patterns go in `~/.clicoder/harness/harness.json`.
- **The section order is fixed, not configurable.** §8 makes the order the cache contract.
- **`test` patterns, `profiles/` and `history/` are left for later.** Plan 3 uses the first two (test status in the band, subagents); Plan 4 uses `history/`.
- **Compaction runs at the start of a turn**, never mid-turn, so no `tool_use` is left unpaired. If it fails, the turn continues on the full history and the band shows a warning.
- **The env message is sent only when its text changed** since the last one in the history: one per day, or after a branch switch. The time of day is not included.
- **`model.ValidEffort`** lives in `model`, so `config` and `harness` share one effort list without importing each other.

## Review Focus

1. A malicious project `harness.json` with `"allow": ["*"]` → no command runs without asking; a warning names the file. → test in Task 2.
2. Resume after `system.md` or a tool description changed → the request prefix is byte-identical to the one the session started with. → test in Task 7.
3. The compaction reply is refused, empty, or only `tool_use` → history unchanged, the turn still runs, the band warns. → test in Task 6.
4. A model without mid-conversation system messages (`claude-sonnet-5`, `claude-opus-4-6`) → no `role:"system"` on the wire; env text rides in the user message. → test in Task 3.
5. A crash right after the compaction event, before the next user message is logged → resume derives `[summary]` and the next request is valid. → test in Task 1.

---

### Task 1: Shared DTOs and session events

**Files:**
- Modify: `internal/model/enums.go`, `internal/model/types.go`; Create: `internal/model/effort.go`, `internal/model/effort_test.go`
- Modify: `internal/session/enums.go`, `internal/session/types.go`, `internal/session/derive.go`; Test: `internal/session/session_test.go`

**Interfaces:**
- Produces:
  - `model.RoleSystem` (appended after `RoleAssistant`).
  - `model.Prefix{System []string; StaticCount int; Tools []ToolSpec}`.
  - `model.Request` gets `TaskBudget int`. `System`/`StaticCount`/`Tools` stay for now; Task 5 fills them from a `Prefix`.
  - `model.ValidEffort(e string) bool` (low|medium|high|xhigh|max).
  - `session.KindSystem`, `session.KindCompaction` (appended after `KindDiscarded`).
  - `session.Start` gets `Prefix *model.Prefix` and `TaskBudget int`.
  - `session.Event` gets `Compact *Compaction`, with `session.Compaction{Prompt string; Usage model.Usage}`. The summary is the event's `Msg`.
  - `session.Derive(evs) []model.Message`: `KindSystem` messages are included; `KindCompaction` resets the history to `[*e.Msg]`.
  - `session.LoggedCount(evs) int`: messages Derive takes from the log, counted with the same rules. It replaces `countMessages` in cmd.
  - `session.LastStart(evs) *Start`.
  - `session.LastInput(evs) int`: Input+CacheRead+CacheWrite of the last `KindAssistant`/`KindDiscarded` usage after the last compaction, else 0.

- [ ] **Step 1: Write failing tests** in `session_test.go`:
  - `TestDeriveCompactionResets`: events user, assistant, compaction(Msg = user "summary"), user "next" → roles `[user, user]`, first text `"summary"`.
  - `TestDeriveCrashAfterCompaction`: events …, compaction → `[summary]` only.
  - `TestDeriveKeepsSystem`: user, system, assistant → roles `[user, system, assistant]`.
  - `TestLoggedCountMatchesDerive`: for the three logs above, `LoggedCount == len(Derive)`. For a log ending in an unanswered `tool_use`, it is `len(Derive)-1`.
  - `TestLastInput`: usage 10/0/90/0 then compaction → 0; after a new assistant event with Input 5, CacheRead 7 → 12.

  Also `model/effort_test.go`: `ValidEffort("max")` is true; `ValidEffort("")` and `ValidEffort("High")` are false.
- [ ] **Step 2: Run** `go test ./internal/session/ ./internal/model/`. Expected: build fails, undefined `KindCompaction`, `ValidEffort`.
- [ ] **Step 3: Implement** the produced items. Then `go generate ./...` (regenerates `role_string.go` and `eventkind_string.go`).
- [ ] **Step 4: Run** `go test ./internal/session/ ./internal/model/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(model,session): system role, prefix DTO, compaction event`.

### Task 2: Layered harness

**Files:**
- Modify: `internal/harness/types.go`, `internal/harness/load.go`; Create: `internal/harness/layers.go`, `internal/harness/env.go`, `internal/harness/errors.go`, `internal/harness/default/harness.json`
- Modify: `internal/harness/default/tools.md` (add the line `Old context is summarized automatically when a conversation grows long.`)
- Test: `internal/harness/load_test.go` (rewrite), `internal/harness/env_test.go`

**Interfaces:**
- Consumes: `model.Prefix`, `model.ToolSpec`, `model.ValidEffort` (Task 1).
- Produces:
  - `harness.Settings{Model, Effort string; Tools, Allow, Deny []string; TaskBudget, ContextWindow int}` with json tags `model, effort, tools, allow, deny, taskBudget, contextWindow`.
  - `harness.Harness{Static, Dynamic []string; Settings Settings; Skills map[string]string; Warnings []string; Hash string}`.
  - `harness.Assemble(layers []Layer) (Harness, error)`, where `Layer{Name string; FS fs.FS; Project bool}`; a nil `FS` is skipped.
  - `harness.Load(home, root string) (Harness, error)`: layers are the embedded `default/` (sub-FS), `os.DirFS(home/.clicoder/harness)` and `os.DirFS(root/.clicoder/harness)`; a missing dir is skipped.
  - `(Harness) Prefix(tools []model.ToolSpec) model.Prefix`: `System = Static+Dynamic`, `StaticCount = len(Static)`.
  - `harness.Env(root string, now time.Time) string`.
  - Errors: `ErrBadSettings`.
- Values:
  - Embedded `harness.json`: model `claude-opus-5-5`, effort `medium`, tools `["edit","grep","read","shell","skill"]`.
  - Embedded `allow`: `config.DefaultAllow` as it is today. Embedded `deny`: `config.DefaultDeny` as it is today.
  - Lessons section text: `"Lessons from earlier sessions:\n" + lines`.
  - Skills section text: `"Skills (load one with the skill tool):\n- name: description"`, sorted by name.
  - Skill name must match `^[a-z0-9][a-z0-9-]*$`, otherwise it is skipped with a warning. Its description is the first non-empty line with leading `#` and spaces trimmed.
  - `Hash` is the full hex SHA-256 over static, dynamic, the re-marshalled settings and the skills (sorted), joined by `\x00`.
  - Env text: `<env>\ndate: 2006-01-02\nos: <GOOS>\nroot: <root>\ngit branch: <name>\n</env>`. The branch comes from `.git/HEAD` `ref: refs/heads/<name>`. Detached HEAD gives `git: detached <first 7>`. A `.git` file means a worktree: follow its `gitdir:`. No git: the line is left out.

- [ ] **Step 1: Write failing tests** with `fstest.MapFS` layers:
  - `TestLayerOverridesPerFile`: a project `system.md` replaces the embedded one; `guardrails.md` stays embedded.
  - `TestSettingsMergePerKey`: a global layer with `{"effort":"low"}` keeps model `claude-opus-5-5`.
  - `TestProjectAllowIgnored`: a project layer with `{"allow":["*"],"deny":["curl*"]}` keeps the embedded allow; deny contains `curl*` and every embedded deny; `Warnings[0]` contains `project harness.json: allow ignored`.
  - `TestBadSettings` (table):
    - invalid JSON
    - effort `"fast"`
    - `taskBudget` 5000

    Each case gives `errors.Is(err, ErrBadSettings)`, and the message names the layer.
  - `TestLessonsCapped`: 75 lines → the dynamic section holds lines 16–75.
  - `TestSkillsIndex`: `skills/b.md` "# Build\nbody", `skills/a.md` "Audit" and `skills/Bad Name.md` → the index lists `a`, then `b`; `Skills["b"] == "# Build\nbody"`; there is one warning.
  - `TestNoDynamicWhenEmpty`: no lessons and no skills → `Dynamic` is empty.
  - `TestHashChangesWithSkillBody`.
  - `TestDefaultSectionsOrder` (kept, adapted to `Static`).

  In `env_test.go`, `TestEnv` (table with a `t.TempDir()` holding `.git/HEAD`) covers branch, detached and no git; the date for `time.Date(2026,12,20,…)` is `2026-12-20`.
- [ ] **Step 2: Run** `go test ./internal/harness/`. Expected: build fails.
- [ ] **Step 3: Implement.**
  - `layers.go` holds the pure merge helpers.
  - Settings are decoded with `json.Unmarshal` onto the accumulated struct, layer by layer; for the project layer, allow and deny are decoded into a separate value first.
  - `Load` builds the three layers and calls `Assemble`.
- [ ] **Step 4: Run** `go test ./internal/harness/`. Expected: PASS. Callers in `cmd` and `agent` tests fail to build until Tasks 5 and 7. Gate on `go test ./internal/harness/ ./internal/model/ ./internal/session/` only.
- [ ] **Step 5: Commit** `feat(harness): layers, harness.json, lessons, skills index, env block`.

### Task 3: llm — breakpoint 2, system role, task budget

**Files:**
- Modify: `internal/llm/request.go`, `internal/llm/models.go`; Test: `internal/llm/anthropic_test.go`, `internal/llm/fallback_test.go` (model table)

**Interfaces:**
- Consumes: `model.RoleSystem`, `model.Request.TaskBudget` (Task 1).
- Produces:
  - `midSystem(model string) bool`. True for: fable and mythos (any version), opus ≥ 4.8, sonnet ≥ 5.5, haiku ≥ 5.5. False for unknown ids.
  - `systemParams` sets breakpoints on section `StaticCount-1` and on the last section, when that section is a different one.
  - `messageParams(msgs, model)`:
    - When `midSystem` is true, a system message becomes `OfSystem` with one text block.
    - Otherwise its text is appended to the previous user message as the block `<system-reminder>\n…\n</system-reminder>`.
    - A system message that does not follow a user message is an error.
  - `TaskBudget > 0` (only when `adaptiveThinking`) sets `OutputConfig.TaskBudget = BetaTokenTaskBudgetParam{Total: n}` and appends beta `AnthropicBetaTaskBudgets2026_03_13` (after any fallback beta).

- [ ] **Step 1: Write failing tests** that read the captured request JSON:
  - `TestTwoCacheBreakpoints`: System `[a,b,c,d]`, StaticCount 3 → `cache_control` on `system[2]` and `system[3]` only. StaticCount 4 → `system[3]` only.
  - `TestSystemMessageOnSupportedModel`: `claude-opus-5-5`, messages user, system "env" → the last message is `{"role":"system","content":[{"type":"text","text":"env"}]}`.
  - `TestSystemMessageFoldedOnOlderModel`: `claude-sonnet-5` → no `"role":"system"`; the user message's last block text is `<system-reminder>\nenv\n</system-reminder>`.
  - `TestTaskBudget`: TaskBudget 50000 → `output_config.task_budget == {"type":"tokens","total":50000}` and the `anthropic-beta` header contains `task-budgets-2026-03-13`. TaskBudget 0 → neither.
  - `TestMidSystemModels` (table):
    - true: `claude-opus-5-5`, `claude-opus-4-8`, `claude-sonnet-5-5`, `claude-haiku-5-5`, `claude-fable-5-2`
    - false: `claude-sonnet-5`, `claude-opus-4-6`, `claude-haiku-4-5`, `gpt-x`
- [ ] **Step 2: Run** `go test ./internal/llm/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/llm/`. Expected: PASS, including Plan 1's tests.
- [ ] **Step 5: Commit** `feat(llm): second cache breakpoint, mid-conversation system messages, task budget`.

### Task 4: budget windows, band warning, skill tool

**Files:**
- Create: `internal/budget/window.go`; Modify: `internal/budget/budget_test.go`
- Modify: `internal/ui/types.go`, `internal/ui/band.go`, `internal/ui/ui_test.go`
- Create: `internal/tool/skill.go`; Modify: `internal/tool/types.go`, `internal/tool/schema_test.go`; Test: `internal/tool/skill_test.go`

**Interfaces:**
- Produces:
  - `budget.Windows map[string]int` (the three models at 1,000,000).
  - `budget.Window(model string, override int) int`: override if > 0, else the table, else 200,000.
  - `budget.ShouldCompact(used, window int) bool`: `used*10 > window*7`.
  - `ui.BandData` gets `Warn string`; when set, `Band` appends ` · ⚠ <Warn>`.
  - `tool.Skill{Skills map[string]string}`:
    - Spec name `skill`, input `{"name": string}` (required).
    - Description: `Load a skill's instructions by name. Available skills are listed in the system prompt.`
    - `Run` returns the body.
    - An unknown name gives a `ErrBadInput`-wrapped error listing the sorted names.

- [ ] **Step 1: Write failing tests:**
  - `TestWindow`: override 5 → 5; `claude-opus-5-5` → 1e6; `x` → 200000.
  - `TestShouldCompact`: (700000, 1e6) → false; (700001, 1e6) → true.
  - `TestBandWarn`: `Warn: "cache prefix changed"` → the band ends with `· ⚠ cache prefix changed`.
  - `TestSkillRun`: known → body; unknown `zz` → `errors.Is(err, ErrBadInput)` and the message contains `a, b`.
  - `skill` is added to the schema test, so the strict-schema rules and the 25-word limit apply.
- [ ] **Step 2: Run** `go test ./internal/budget/ ./internal/ui/ ./internal/tool/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same command. Expected: PASS.
- [ ] **Step 5: Commit** `feat(budget,ui,tool): context windows, band warning, skill tool`.

### Task 5: agent — pinned prefix, env messages, prefix check

**Files:**
- Modify: `internal/agent/types.go`, `internal/agent/loop.go`, `internal/agent/step.go`; Create: `internal/agent/tools.go`
- Test: `internal/agent/loop_test.go` (`newAgent` adapts), `internal/agent/prefix_test.go`

**Interfaces:**
- Consumes: `model.Prefix`, `session.KindSystem`, `budget.Window`/`ShouldCompact` (Tasks 1 and 4).
- Produces:
  - `Agent` drops `Harness harness.Harness` and gets:
    - `Prefix model.Prefix`
    - `HarnessHash string`
    - `Env func() string` (nil → no env messages)
    - `Used int`: input tokens of the last request; set after every step, and by cmd on resume.
  - `agent` no longer imports `harness`.
  - `Config` gets `TaskBudget int` and `Window int`.
  - `TurnResult` gets `Warn string`.
  - `agent.Specs(tools []Tool) []model.ToolSpec`.
  - `agent.Select(all []Tool, names []string) ([]Tool, error)`: tools in `names` order; an unknown name gives `ErrUnknownTool` (new, in `errors.go`).
  - `request()` builds from `a.Prefix`, `a.History` and `a.Cfg.TaskBudget`.
  - `readOnlyTools` gets `skill`.
  - In `Turn`, after the user message is logged: when `a.Env != nil`, `e := a.Env()`, and `e` differs from the text of the last `RoleSystem` message in `History`, record `KindSystem` with `Message{Role: RoleSystem, Blocks: [text e]}`.
  - `step` compares its `PrefixHash` with the previous request's hash in this agent (`a.lastPrefix`); a difference sets `TurnResult.Warn = "cache prefix changed"`.
  - `RequestMeta` gets `Series int`: 0 at start, +1 per compaction (Task 6).

- [ ] **Step 1: Write failing tests** in `prefix_test.go`:
  - `TestEnvSentOnceWhileUnchanged`: Env returns "E" for two turns, then "F" → the system messages in history are `E` (after turn 1's user message) and `F` (after turn 3's user message). Each one directly follows a user message.
  - `TestRequestUsesPinnedPrefix`: Prefix `{System:[s1,s2], StaticCount:1, Tools:[spec x]}` → the provider sees exactly those, even when `a.Tools` holds a tool whose `Spec().Description` differs.
  - `TestTaskBudgetInRequest`: Cfg.TaskBudget 30000 → `req.TaskBudget == 30000`.
  - `TestSelect`: `["shell","read"]` → that order; `["nope"]` → `ErrUnknownTool`.
  - `TestPrefixChangeWarns`: mutating `a.Prefix.System` between turns gives `res.Warn == "cache prefix changed"`; an unchanged prefix gives `""`.
- [ ] **Step 2: Run** `go test ./internal/agent/`. Expected: FAIL.
- [ ] **Step 3: Implement.** In `newAgent` (tests), `Prefix` is built from the test tools via `Specs`.
- [ ] **Step 4: Run** `go test ./internal/agent/`. Expected: PASS, with every Plan 1 agent test still green.
- [ ] **Step 5: Commit** `feat(agent): pinned prefix, env system messages, prefix-change warning`.

### Task 6: agent — compaction

**Files:**
- Create: `internal/agent/compact.go`; Test: `internal/agent/compact_test.go`

**Interfaces:**
- Consumes: `session.KindCompaction`, `session.Compaction`, `budget.ShouldCompact`, `budget.Window` (Tasks 1 and 4); `Agent.Used`, `Config.Window` (Task 5).
- Produces:
  - `const compactPrompt = "Summarize this conversation so work can continue in a fresh one: the goal, decisions made, files changed, current state and next steps. Reply with the summary only; do not call tools."`
  - `(a *Agent) compact(ctx) error`. It runs at the top of `Turn`, before the user message, when `ShouldCompact(a.Used, a.Cfg.Window)`:
    1. Log `request/meta` with `Series+1`.
    2. Stream a request = prefix + `History` + user `compactPrompt`, with `onText` discarded.
    3. The summary is the response's text blocks. If it is empty, or the stop is refusal or max_tokens, the call fails and nothing is logged except a `KindDiscarded` event with the response (as `step` does).
    4. On success, log `KindCompaction` with `Msg = user "Summary of the earlier conversation:\n" + summary` and `Compact{Prompt, Usage}`, then set `History = [that msg]`, `Used = 0`, and add the usage to the turn.
  - On error: `TurnResult.Warn = "compaction failed: " + err` and the turn continues on the old history.
  - `context.Canceled` during compaction cancels the turn as usual.

- [ ] **Step 1: Write failing tests:**
  - `TestCompactionStartsFreshConversation`:
    - Setup: `Used = 800_000`, `Window = 1_000_000`, provider replies "S" then "ok".
    - The second request's messages are `[user "Summary of the earlier conversation:\nS", user "q"]`.
    - The log holds `KindCompaction`, and `session.Derive(log)` equals the agent's `History`.
    - Earlier logged events are unchanged: the file prefix is byte-identical.
  - `TestNoCompactionBelowThreshold`: `Used = 700_000` → one request.
  - `TestCompactionFailureKeepsHistory` (table): refusal, empty, `tool_use` only, provider error → `History` keeps its old length + the new turn, `res.Warn` starts with `compaction failed`, and the turn's answer arrives.
- [ ] **Step 2: Run** `go test ./internal/agent/ -run Compact`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/agent/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(agent): compaction into a fresh conversation from a summary`.

### Task 7: config + cmd wiring

**Files:**
- Modify: `internal/config/types.go`, `internal/config/load.go`, `internal/config/load_test.go`
- Modify: `cmd/clicoder/run.go`, `cmd/clicoder/repl.go`; Tests: `cmd/clicoder/run_test.go`, `cmd/clicoder/harness_test.go`
- Modify: `internal/agent/policy_bypass_test.go` (`TestDefaultAllowIsReadOnly` reads the embedded harness allow list via a test helper, or moves to `internal/harness`)

**Interfaces:**
- Consumes: everything above.
- Produces:
  - `config.Config` drops `Allow`/`Deny`, and `DefaultAllow`/`DefaultDeny` are deleted. Their values now live in the embedded `harness.json`.
  - The `--model` default is `CLICODER_MODEL` or `""`, and the `--effort` default is `""`. An empty value means "from harness". A non-empty effort is checked with `model.ValidEffort`.
  - `build` in cmd:
    1. `h, err := harness.Load(home, cfg.Root)` with `home` from `os.UserHomeDir()` (an error there means no global layer).
    2. Print each `h.Warnings` line to `pr.Out` as `warning: …`.
    3. Model and effort are `cmp.Or(cfg.X, h.Settings.X)`, then `sessionSettings` on resume.
    4. A fresh session: `tools = agent.Select(all, h.Settings.Tools)`, `prefix = h.Prefix(agent.Specs(tools))`, `TaskBudget = h.Settings.TaskBudget`.
    5. On resume, when `session.LastStart(evs).Prefix != nil`:
       - `prefix` is the logged one.
       - `tools = agent.Select(all, names of prefix.Tools)`.
       - `TaskBudget` is the logged value.
       - `HarnessHash` is the logged hash.
       - If `h.Hash` differs from it, print `note: harness changed since this session started; it keeps its own (a1b2c3). Start a new session to use the new one.`
       - An older log without a prefix uses the fresh path.
    6. `Start` logs `Prefix`, `TaskBudget` and `HarnessHash`.
    7. `Env` is the closure `func() string { return harness.Env(cfg.Root, time.Now()) }`.
    8. `Used = session.LastInput(evs)`, and `Window = budget.Window(model, h.Settings.ContextWindow)`.
  - `all` = read, grep, edit, shell, and `tool.Skill{Skills: h.Skills}`. On a fresh session `skill` is dropped from the selection when `len(h.Skills) == 0`, so an empty tool costs no tokens.
  - The band passes `res.Warn`.
  - `countMessages` is removed in favour of `session.LoggedCount`.

- [ ] **Step 1: Write failing tests** in `harness_test.go`, using `testConfigAt` and a temp root with `.clicoder/harness/`:
  - `TestProjectHarnessUsed`: a project `system.md` "PROJECT RULES" → the first request's `System[0] == "PROJECT RULES"`.
  - `TestResumeKeepsPinnedPrefix`:
    1. Turn 1 runs.
    2. Overwrite the project `system.md` and add `skills/x.md`.
    3. Resume and run turn 2.
    4. Turn 2's `System` and `Tools` equal turn 1's, and the output contains `harness changed since this session started`.
  - `TestProjectAllowWarning`: project `harness.json` `{"allow":["*"]}` → the output contains `warning: project harness.json: allow ignored`, and a `shell` call still asks.
  - `TestHarnessModelDefault`: project `{"model":"claude-sonnet-5-5"}` without `--model` → the request model is `claude-sonnet-5-5`. With `--model claude-opus-5-5` the flag wins.
  - `TestEnvMessageSent`: the first request's last message has `Role == model.RoleSystem` and its text contains `<env>`.

  Adapt `TestConfigDefaults`: Model `""` and Effort `""` when no flag or env is set.
- [ ] **Step 2: Run** `go test ./cmd/clicoder/ ./internal/config/`. Expected: FAIL.
- [ ] **Step 3: Implement.** Keep `run.go` ≤ 250 lines: move prefix and tool selection into `cmd/clicoder/prefix.go`.
- [ ] **Step 4: Full gate:** `go generate ./... && go vet ./... && go test ./... && golangci-lint run && go run ./tools/archcheck ./...`. Expected: all pass, 0 issues.
- [ ] **Step 5: Smoke:** `go install -trimpath -ldflags "-s -w" ./cmd/clicoder` and `echo "" | clicoder --quiet --root <scratch>`. Expected: exit 0, and the session log's first line holds `"prefix"`.
- [ ] **Step 6: Commit** `feat(cmd,config): wire layered harness, pinned session prefix, env and compaction`.

---

## Later plans (unchanged scope)

- **Plan 3 — Hooks + subagents:** event bus, `.clicoder/hooks.json`, approval via `pre-tool`, `task(profile, prompt)` with `profiles/`, `subagent/link`, `test` patterns in `harness.json` + test ✓/✗ in the band.
- **Plan 4 — Evolve:** git HEAD + patch in `Start`, reflect → probe → compare → adopt, `history/<hash>/`, lessons writing, `--rollback`, `--global`.
