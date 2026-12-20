# Plan 4 — `clicoder evolve` Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `clicoder evolve` improves the harness from session logs. It runs only when the user invokes it, and it never adopts a change without asking (unless `--yes` is given):
- **reflect:** compute deterministic metrics, then ask the model for ≤ k file edits;
- **probe:** replay the session's first task for each candidate in an isolated git worktree;
- **compare:** score each probe against the first turn in the log;
- **adopt:** show the diff, confirm, write, snapshot to `history/`, add a lesson.

`--rollback <hash>` restores an earlier snapshot.

**Architecture:**
- New package `internal/evolve` (level 3, above `agent`).
  - Pure core: metrics, scoring, diff, prompt building and reply parsing.
  - IO edges: the layer files and history; git through `tool`.
  - Probing is injected as a function, which `cmd` builds from the same wiring as a normal session, so evolve never duplicates agent construction.
- Each new session records the code state it ran on: git HEAD plus the uncommitted diff. It is captured in the background at startup (the startup budget is 20 ms) and logged before the first turn.

**Tech Stack:** Go 1.25 stdlib; the `git` executable (required by evolve only). `github.com/anthropics/anthropic-sdk-go/v2` v2.25.0, only inside `internal/llm` (no change in this plan).

**Spec:** `docs/superpowers/specs/2026-12-19-harness-design.md`. Binding sections: §2 (anti-goals), §5.2 (`history/<hash>/`), §12, §12a (git state, first-turn compare, write layer), §13 (200k, k=2, deterministic scoring). Plans 1–3 are merged to `main`. Rules: `CLAUDE.md`, `.claude/rules/*.md`.

## Global Constraints

- All earlier Global Constraints still hold:
  - file layout;
  - size limits (file 250, func 50, params 4, nesting 3, line 120, gocognit 15);
  - import direction (`evolve` may import any level below it);
  - append-only log;
  - SDK only in `internal/llm`.
- Persisted enum `session.EventKind`: append `KindGit` at the end; run `go generate ./...`.
- Command line:
  - `clicoder evolve [--session <id> | --last N] [--k 2] [--budget 200k] [--yes] [--global] [--root DIR]`.
  - `clicoder evolve --rollback <hash> [--global] [--root DIR]`.
- Defaults:
  - `--last 1`, `--k 2`, `--budget 200k`.
  - `k` is 1..5.
  - `--budget` accepts `200000`, `200k`, `1.5M`.
  - `--session` and `--last` together is an error.
- Evolve needs a git repository at `--root`. Otherwise it fails with `evolve needs a git repository`.
- Code state: `model.GitState{Head string; Patch []byte; TooLarge bool}`.
  - `Patch` is `git diff HEAD --binary` (tracked files only).
  - A patch over 1 MiB (1 << 20 bytes) sets `TooLarge` and drops `Patch`; such a session cannot be replayed.
- Budget:
  - It counts **weighted tokens**: `Input + CacheWrite + Output + CacheRead/10`.
  - Reflect and all probes together stay under the budget, overshooting by at most one request.
  - After reflect, the rest is split evenly across the candidates.
- Files a candidate may replace: `system.md`, `tools.md`, `skills/<name>.md` (name matches `^[a-z0-9][a-z0-9-]*$`).
  - Content is non-empty and ≤ 16 KiB.
  - `reason` is non-empty.
  - `lesson` is one line, ≤ 200 chars.
  - Never `guardrails.md`, `harness.json`, `lessons.md` or profiles.
- Compare (deterministic, no LLM judge):
  - A candidate qualifies only if its first-turn status is `done` and its test result is no worse than the baseline's:
    - base `pass` → the candidate must be `pass`;
    - base `none` → the candidate must not be `fail`;
    - base `fail` → any result.
  - It wins only if its weighted tokens are below the baseline's, or equal with fewer steps. The best winner has the lowest weighted tokens, then the fewest steps.
- Probe:
  - Runs in a fresh `git worktree add --detach` at the session's HEAD, with the patch applied.
  - The current project harness layer is copied in, then the candidate is applied to the worktree's project layer.
  - Same model and effort as the baseline session; no `task_budget`.
  - Non-interactive: shell commands that would ask are denied; allowed are `allow` ∪ `test` patterns under the normal safety rules; the deny list applies.
  - Hooks: from `~/.clicoder/hooks.json`, and the project hooks.json only when trusted for the **main** root.
  - The worktree is removed on every path, including Ctrl+C.
- Layer: `<root>/.clicoder/harness/`, or `~/.clicoder/harness/` with `--global`.
  - Layer files: `system.md`, `guardrails.md`, `tools.md`, `lessons.md`, `harness.json`, `skills/*.md`, `profiles/*.json`.
  - Layer hash: first 12 hex characters of the SHA-256 over sorted `path\x00content\x00`.
  - Snapshots go to `<layer>/history/<hash>/`.
- Lessons: append, drop exact duplicates (case-insensitive, trimmed), keep the last 60 non-empty lines.

## Rulings made while planning

- **Git state is its own event, `KindGit`, logged before the first turn**, not inside `session/start` as §12a says. Capturing it (`git rev-parse`, `git diff`) takes tens of milliseconds on Windows; doing it in the background keeps startup under 20 ms. It is captured only for new sessions; a resumed session keeps its original state. Cost if wrong: a crash before the first turn leaves the session without git state, so it cannot be replayed.
- **Untracked files are not in the patch.** `git diff HEAD` covers tracked files; adding untracked ones needs per-file `--no-index` diffs. Cost if wrong: a probe misses files the user created but never added, and may fail where the original turn passed. The candidate then just doesn't qualify.
- **A candidate replaces one whole file instead of a diff.** It is deterministic to apply and shown to the user as a line diff. `guardrails.md` is never editable: with `--yes`, a weakened guardrail could otherwise be adopted unseen.
- **Probes are non-interactive by denying, not by `--yes`.** Only allow-listed and test-pattern commands run. Evolve's `--yes` means "adopt without asking" and never "run shell without asking". Cost if wrong: a probe that needs another command fails and its candidate doesn't qualify.
- **Probes get no `task_budget`.** The baseline had none, so the comparison stays fair. The hard cap is a provider wrapper that refuses the next request once the probe's share is spent.
- **With `--global`, probes still place the candidate in the worktree's project layer.** The effect is the same unless the project layer has that file too; then the adopt step warns that the project file overrides the global one.
- **Snapshots on adopt:** the current layer is snapshotted (if not already) before writing, and the new layer after, so `--rollback` can always return to the state before an adopt.
- **Session selection:** with `--last N`, the newest N top-level session logs (subagent logs, whose `Start.Parent` is set, are skipped) feed reflect's metrics. Probes replay the newest of them that is replayable.

## Review Focus

1. The user's working tree is never touched by a probe:
   - Shell runs in the worktree, and on success, error and cancel the worktree is gone (`git worktree list` shows only the main one).
   - The user's files are byte-identical afterwards.
   - Tests: Task 6 (`TestProbeWorktreeRemoved`) and Task 7 (`TestEvolveEndToEnd`).
2. A session that cannot be replayed (no `KindGit`, `TooLarge`, HEAD no longer exists, not a git repo) gives a clear error before any model call. Test: Task 6 (`TestNotReplayableNoTokens`).
3. A malformed reflect reply is handled:
   - Bad replies: prose, a fenced block, `"file":"../x"`, `"file":"guardrails.md"`, content over 16 KiB, a two-line lesson.
   - Invalid candidates are dropped with a warning.
   - Zero valid candidates → `nothing to try`, no probes.
   - Test: Task 4 (`TestParseCandidates`).
4. Budget: the total never exceeds the budget by more than one request, and a budget too small for the probes (share < 20000) errors before probing. Test: Task 6 (`TestBudgetSplitAndCap`).
5. Writing and rollback:
   - A layer dir reached through a link is refused.
   - An unknown rollback hash errors and leaves the layer unchanged.
   - Rollback restores bytes exactly, including removing a skill file added after the snapshot.
   - Test: Task 5 (`TestLayerLinkRefused`, `TestRollbackExact`).

---

### Task 1: Code state — `model.GitState`, `KindGit`, git helpers in `tool`

**Files:**
- Modify: `internal/model/types.go`, `internal/session/enums.go`, `internal/session/types.go`
- Create: `internal/tool/git.go`, `internal/tool/git_test.go`; Modify: `internal/tool/errors.go`

**Interfaces:**
- Produces:
  - `model.GitState{Head string; Patch []byte; TooLarge bool}` (json `head`, `patch`, `tooLarge`).
  - `session.KindGit` and `Event.Git *model.GitState` (json `git`).
  - `tool.ErrNotRepo`.
  - `tool.GitState(ctx context.Context, root string) (model.GitState, error)`:
    - It returns `ErrNotRepo` when `root/.git` is missing, without running git.
    - It runs `git -C root rev-parse HEAD` and `git -C root diff HEAD --binary`.
  - `tool.WorktreeAdd(ctx context.Context, repo, dir, head string) error` runs `git -C repo worktree add --detach dir head`.
  - `tool.WorktreeRemove(ctx context.Context, repo, dir string) error` runs `git worktree remove --force`, then `os.RemoveAll(dir)`, then `git worktree prune`. It returns the first error and still runs every step.
  - `tool.ApplyPatch(ctx context.Context, dir string, patch []byte) error` runs `git -C dir apply --binary` with the patch on stdin. An empty patch is a no-op.
  - git runs directly (`exec.CommandContext("git", ...)`), not through the shell.

- [ ] **Step 1: Write the failing tests.** A helper `gitRepo(t)` runs `git init`, sets a local user, writes `a.txt` = `one`, and commits. Skip the test if `git` is not on PATH.
  - `TestGitStateClean`: Head is 40 hex chars, Patch is empty, TooLarge is false.
  - `TestGitStateDirty`: after `a.txt` = `two`, Patch contains `+two`.
  - `TestGitStateTooLarge`: a tracked file grows by 1.1 MiB → `TooLarge`, and Patch is nil.
  - `TestGitStateNotRepo`: on `t.TempDir()` → `errors.Is(err, ErrNotRepo)`.
  - `TestWorktreeRoundTrip`:
    - WorktreeAdd at Head into a new temp dir, then ApplyPatch with the dirty patch: the worktree's `a.txt` is `two`, and the repo's `a.txt` is unchanged.
    - After WorktreeRemove, the dir is gone and `git worktree list` has one line.
- [ ] **Step 2: Run** `go test ./internal/tool/ -run 'Git|Worktree'`. Expected: build failure on the undefined names.
- [ ] **Step 3: Implement** the types, enum value and helpers; run `go generate ./...`.
- [ ] **Step 4: Run** `go test ./internal/tool/ ./internal/session/ ./internal/model/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(tool,session,model): git code state and worktree helpers`

### Task 2: Sessions record their code state

**Files:**
- Modify: `cmd/clicoder/run.go`, `cmd/clicoder/repl.go`, `cmd/clicoder/types.go`
- Test: `cmd/clicoder/git_test.go`

**Interfaces:**
- Consumes: `tool.GitState`, `session.KindGit` (Task 1).
- Produces:
  - `replState.git <-chan model.GitState`: nil for resumed sessions and for non-repos.
  - `build` starts `tool.GitState(ctx, root)` in a goroutine for a new session.
  - Before the first `Turn`, the REPL waits for the result and logs `KindGit` once.
  - A non-repo or a git error logs nothing.

- [ ] **Step 1: Write the failing tests**
  - `TestGitStateLogged`: root is a git repo (helper as in Task 1) with a dirty `a.txt`. After one turn, the log has exactly one `KindGit`, after `KindStart` and before the first `KindUser`, with `Head` set and `Patch` containing the change.
  - `TestGitStateNotForResume`: resuming that session and running one more turn adds no second `KindGit`.
  - `TestNoGitStateOutsideRepo`: a plain temp root → no `KindGit`.
- [ ] **Step 2: Run** `go test ./cmd/... -run GitState`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./cmd/...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(cmd): sessions log their git code state before the first turn`

### Task 3: `internal/evolve` pure core — metrics, scoring, diff; `config` evolve flags

**Files:**
- Create: `internal/evolve/types.go`, `metrics.go`, `compare.go`, `diff.go`, and tests `metrics_test.go`, `compare_test.go`, `diff_test.go`. Follow the `new-package` skill.
- Create: `internal/config/evolve.go`, `internal/config/evolve_test.go`; Modify: `internal/config/types.go`, `internal/config/errors.go`

**Interfaces:**
- Produces:
  - `evolve.TurnStats{Status string; Usage model.Usage; Steps int; Test model.TestStatus}`.
  - `evolve.Metrics{ID string; Turns, Steps, ToolErrors, Corrections int; Usage model.Usage; Tests []model.TestStatus; Errors []string}`.
    - `Errors`: up to 10 entries, `"<tool>: <text>"`, each text capped at 300 bytes.
    - `Corrections`: user turns after the first, not counting `[turn-end hook]` messages.
  - `func Collect(id string, evs []session.Event) Metrics`.
  - `func FirstTurn(evs []session.Event) (task string, st TurnStats, ok bool)`: the first `KindUser` text after the first `KindStart`, plus the first `KindTurnEnd` after it.
  - `func Weighted(u model.Usage) int` = `Input + CacheWrite + Output + CacheRead/10`.
  - `evolve.Candidate{File, Content, Reason, Lesson string}`.
  - `evolve.Outcome{Candidate Candidate; Stats TurnStats; Err error}`.
  - `func Better(base, c TurnStats) (bool, string)`: the reason when false is `did not finish: <status>`, `tests worse: <base> → <c>`, or `not cheaper`.
  - `func Pick(base TurnStats, outs []Outcome) int`: the winner's index, or -1.
  - `func Table(base TurnStats, outs []Outcome) string`.
  - `func Diff(old, new string) string`: a line diff; lines prefixed `  `, `- `, `+ `; unchanged runs longer than 4 lines are folded to two context lines on each side and `  …`.
  - `config.Evolve{Root, Home, Session, Rollback string; Last, K, Budget int; Yes, Global bool}`.
  - `func LoadEvolve(args []string) (Evolve, error)`, with defaults per Global Constraints.
  - `func ParseBudget(s string) (int, error)`.
  - `config.ErrBadFlag`.

- [ ] **Step 1: Write the failing tests**
  - `TestCollect`, on a hand-built log:
    - 2 user turns: the first, a `[turn-end hook] x` nudge, then a second.
    - 1 tool error on `shell` (tool name found through the tool_use id).
    - `TurnEnd`s with `TestFail` then `TestPass`.
    - Expect `Turns 2, Corrections 1, ToolErrors 1, Errors[0]` prefix `shell: `, and `Tests [TestFail TestPass]`.
  - `TestFirstTurn`: returns the first task text and the first `TurnEnd`'s stats; `ok` is false when there is no `TurnEnd`.
  - `TestWeighted`: `{Input 100, CacheWrite 20, Output 30, CacheRead 1000}` → 250.
  - `TestBetter`, table:
    - base pass / c fail → false, `tests worse`;
    - base none / c none, cheaper → true;
    - base fail / c fail, cheaper → true;
    - c status `error: x` → `did not finish`;
    - equal tokens, fewer steps → true;
    - equal tokens, equal steps → `not cheaper`.
  - `TestPick`: of 3 outcomes, one has an `Err`, one doesn't qualify, one wins. The winner's index is returned; with none winning, -1.
  - `TestTable`: has a header row, a `baseline` row and one row per outcome; the winner row ends with `✓`.
  - `TestDiff`: `Diff("a\nb\nc", "a\nB\nc") == "  a\n- b\n+ B\n  c\n"`; folding: 10 equal lines around one change show `  …`.
  - `TestLoadEvolve`:
    - defaults: `K 2, Last 1, Budget 200000`;
    - `--budget 1.5M` → 1500000;
    - `--k 6` → `ErrBadFlag`;
    - `--session x --last 2` → `ErrBadFlag`;
    - `--rollback abc` sets Rollback.
- [ ] **Step 2: Run** `go test ./internal/evolve/ ./internal/config/`. Expected: build failure.
- [ ] **Step 3: Implement.** `Diff` uses an LCS table (O(n·m), fine for harness files ≤ 16 KiB).
- [ ] **Step 4: Run** `go test ./internal/evolve/ ./internal/config/ && go run ./tools/archcheck ./...`. Expected: PASS; archcheck OK.
- [ ] **Step 5: Commit** `feat(evolve,config): metrics, deterministic scoring, line diff, evolve flags`

### Task 4: Reflect — prompt, effective harness files, reply parsing

**Files:**
- Create: `internal/evolve/reflect.go`, `internal/evolve/reflect_test.go`
- Create: `internal/harness/effective.go`, `internal/harness/effective_test.go`

**Interfaces:**
- Consumes: `Metrics`, `Candidate` (Task 3); `agent.Provider`.
- Produces:
  - `func harness.Effective(home, root string) (map[string]string, error)`: the content the layers resolve to for `system.md`, `guardrails.md`, `tools.md`, `lessons.md` and every `skills/<name>.md`, keyed by those paths.
  - `evolve.ReflectInput{Model, Effort string; K int; Metrics []Metrics; Task string; Files map[string]string}`.
  - `func Reflect(ctx context.Context, p agent.Provider, in ReflectInput) ([]Candidate, []string, model.Usage, error)` returns the candidates, warnings and usage. It sends one request with:
    - `System: []string{reflectSystem(k)}`, `StaticCount: 1`;
    - one user message `reflectInput(in)`;
    - no tools, `MaxTokens` 64000.
  - `func parseCandidates(text string, k int) ([]Candidate, []string)`:
    - It takes the outermost `{…}` in the text (tolerates prose and code fences) and decodes `{"candidates":[…]}`.
    - It applies the Global Constraints rules, dropping each invalid candidate with a warning, and keeps the first k.
  - `reflectSystem(k)` text, exact:
    `You improve a coding agent's harness: the instruction files it runs with. You get metrics from its recent sessions and the current files. Propose at most {k} edits that would let the agent reach the same result with fewer tokens and fewer steps, and tests no worse. Each edit replaces one whole file. Files you may edit: system.md, tools.md, skills/<name>.md. Keep files short; remove more than you add when you can. Reply with JSON only: {"candidates":[{"file":"tools.md","content":"<full new file>","reason":"<one sentence>","lesson":"<one line for lessons.md>"}]}. Reply {"candidates":[]} when nothing would help.`
  - `reflectInput` layout:
    - `Sessions:` with one line per metrics entry: id, turns, steps, weighted tokens, tool errors, corrections, tests.
    - `First task:` with the task text capped at 4 KiB.
    - `Tool errors:` listing the errors.
    - `Current files:` with each file as `<file name="…">…</file>`, sorted by name.

- [ ] **Step 1: Write the failing tests**
  - `TestEffective`:
    - A project `tools.md` overrides the embedded one.
    - `guardrails.md` comes from embedded.
    - A project skill `skills/x.md` appears as key `skills/x.md`.
  - `TestParseCandidates`, table:
    - valid JSON in a ```json fence inside prose → 1 candidate;
    - `"file":"../x"` dropped;
    - `"file":"guardrails.md"` dropped;
    - `"file":"skills/Bad.md"` dropped;
    - 17 KiB content dropped;
    - empty reason dropped;
    - a lesson with `\n` dropped;
    - 3 valid with k=2 → 2;
    - plain prose → 0 candidates and 1 warning.
  - `TestReflectRequest`, with a fake provider:
    - The request has no tools and `System[0]` contains `at most 2 edits`.
    - The user text contains `First task:` and `<file name="tools.md">`.
    - The returned usage equals the response's.
- [ ] **Step 2: Run** `go test ./internal/evolve/ ./internal/harness/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/evolve/ ./internal/harness/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(evolve,harness): reflect prompt and candidate parsing`

### Task 5: Layer files — hash, snapshot, apply, lessons, rollback

**Files:**
- Create: `internal/evolve/layer.go`, `internal/evolve/layer_test.go`; Modify: `internal/evolve/errors.go`

**Interfaces:**
- Consumes: `Candidate` (Task 3).
- Produces:
  - `func LayerHash(dir string) (string, error)`.
  - `func Snapshot(dir string) (string, error)`: writes `dir/history/<hash>/` unless it exists, and returns the hash.
  - `func Apply(dir string, c Candidate) error`: writes `c.File`, then the lessons, through `AddLesson`.
  - `func AddLesson(text, lesson string) string` (pure).
  - `func Restore(dir, hash string) error`: removes the layer files, then copies the snapshot in; `history/` and other files are untouched. An unknown hash → `ErrNoSnapshot`, with nothing changed.
  - `func CopyLayer(src, dst string) error`: copies the layer files only.
  - Every write refuses a path whose existing components from the layer's parent `.clicoder` down are links → `ErrLink`.
  - `ErrNoSnapshot`, `ErrLink`.

- [ ] **Step 1: Write the failing tests** (`t.TempDir()` as root; the layer is `root/.clicoder/harness`):
  - `TestLayerHashStable`: same files → same hash; any byte changed → different; files under `history/` and `sessions/` don't count.
  - `TestApplyAndLesson`: Apply `{File:"tools.md", Content:"T", Lesson:"use grep"}` writes `tools.md` = `T` and `lessons.md` ending in `use grep`. Applying the same lesson again doesn't duplicate it.
  - `TestAddLessonCap`: 60 lines + 1 new → 60 lines, the oldest dropped.
  - `TestRollbackExact`:
    - Snapshot A, apply a candidate adding `skills/new.md`, snapshot B.
    - `Restore(dir, A)` → the layer bytes equal A's, `skills/new.md` is gone, and `history/` still has A and B.
  - `TestRestoreUnknownHash`: `ErrNoSnapshot`, and the layer is unchanged.
  - `TestLayerLinkRefused` (junction on Windows, symlink elsewhere; the `link` helper as in `internal/harness/link_test.go`): `.clicoder/harness` is a link to an outside dir → Apply returns `ErrLink`, and the outside dir is unchanged.
- [ ] **Step 2: Run** `go test ./internal/evolve/ -run 'Layer|Apply|Lesson|Rollback|Restore'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/evolve/`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(evolve): layer snapshots, apply, lessons, rollback`

### Task 6: `evolve.Run` — select, reflect, probe, compare, adopt

**Files:**
- Create: `internal/evolve/run.go`, `internal/evolve/probe.go`, `internal/evolve/budget.go`, `internal/evolve/run_test.go`; Modify: `types.go`, `errors.go`

**Interfaces:**
- Consumes: everything in Tasks 1, 3, 4 and 5.
- Produces:
  - `evolve.Options{Root, Home, Session string; Last, K, Budget int; Yes, Global bool}`.
  - `evolve.ProbeSpec{Root, MainRoot, Task, Model, Effort string; Provider agent.Provider}`.
  - `evolve.Deps`:
    - `Provider agent.Provider`;
    - `Probe func(ctx context.Context, ps ProbeSpec) (logPath string, err error)`;
    - `Confirm func(question string) (bool, error)`;
    - `Out io.Writer`.
  - `func Run(ctx context.Context, o Options, d Deps) error`, in order:
    1. Root must be a git repo (`tool.GitState` → `ErrNotRepo` → `evolve needs a git repository`).
    2. Select the sessions (see the Ruling).
    3. Find the newest replayable one: it has `KindGit`, not `TooLarge`, and a `FirstTurn`. None → `ErrNotReplayable`.
    4. `Reflect` within the budget.
    5. Zero candidates → print `nothing to try` and return nil.
    6. Share = (budget − weighted(reflect usage)) / len(candidates). A share < 20000 → `ErrBudget`.
    7. For each candidate, `probeOne`.
    8. `Table`, then `Pick`. No winner → print `No candidate beat the baseline; harness unchanged.`
    9. Otherwise print `Diff`, the reason and the lesson. `Confirm("Adopt <file>? [y/N] ")` unless `Yes`.
    10. `Snapshot`, then `Apply`, then `Snapshot`.
    11. Print `Adopted: harness <new>; undo with clicoder evolve --rollback <old>`.
    12. With `Global` and the project layer having the same file: print a warning.
  - `func Rollback(o Options, hash string, out io.Writer) error`.
  - `probeOne(ctx, …) Outcome`:
    - Temp dir; `WorktreeAdd` at the state's Head; `ApplyPatch`.
    - `CopyLayer` from the main project layer, then `Apply` the candidate in the worktree.
    - `d.Probe` with `capProvider{inner: d.Provider, left: share}`.
    - Read the log; `FirstTurn`.
    - Copy the log to `<root>/.clicoder/evolve/<runID>/<n>.jsonl`. That directory gets a `.gitignore` of `*`.
    - `WorktreeRemove` with `context.WithoutCancel` on every path.
  - `capProvider.Stream` returns `ErrBudget` when `left <= 0` before the call, and subtracts `Weighted(resp.Usage)` after it.
  - `ErrNotReplayable`, `ErrBudget`, `ErrNotRepo` (re-exported from `tool` through `errors.Is`).

- [ ] **Step 1: Write the failing tests**
  - Common setup:
    - A real temp git repo with a session log that has `KindStart`, `KindGit` (real `tool.GitState`), a user task and a `TurnEnd` (`Usage {Input 50000}`, Steps 10, Test pass).
    - A fake provider returns the reflect JSON.
    - A fake `Probe` writes a log with a chosen `TurnEnd` into `ps.Root/.clicoder/sessions/p.jsonl` and returns that path.
  - `TestEvolveAdoptsWinner`:
    - Two candidates; probe 1 uses 30000 tokens and passes, probe 2 uses 60000.
    - With `Yes`: `tools.md` is the candidate's, `lessons.md` has the lesson, and `history/` has 2 snapshots.
    - The output contains `✓` and `--rollback`.
  - `TestEvolveNoWinner`: both probes fail their tests → the layer is unchanged and the output says `harness unchanged`.
  - `TestEvolveConfirmNo`: `Confirm` returns false → the layer is unchanged.
  - `TestNotReplayableNoTokens`, table: no `KindGit`, `TooLarge`, root not a git repo. Each gives the expected error, and the fake provider got 0 requests.
  - `TestBudgetSplitAndCap`:
    - Budget 100000, reflect usage 20000, 2 candidates: each probe's provider refuses after 40000 weighted tokens (the fake probe loops requests until `ErrBudget`). Total weighted ≤ 100000 + one request.
    - Budget 50000 with 2 candidates → `ErrBudget` before any probe.
  - `TestProbeWorktreeRemoved`:
    - The fake probe writes `ps.Root/x.txt`, and its context is cancelled in the middle.
    - The temp worktree dir is gone, `git worktree list` has 1 line, and the main repo has no `x.txt`.
    - The worktree had the patched `a.txt` content, and the candidate in its `.clicoder/harness/`.
- [ ] **Step 2: Run** `go test ./internal/evolve/ -run 'Evolve|Replayable|Budget|Probe'`. Expected: FAIL.
- [ ] **Step 3: Implement.** Keep `Run` ≤ 50 lines by stepping through named helpers (`selectSessions`, `replayable`, `probeAll`, `adopt`).
- [ ] **Step 4: Run** `go test ./internal/evolve/ && go run ./tools/archcheck ./...`. Expected: PASS; archcheck OK.
- [ ] **Step 5: Commit** `feat(evolve): reflect, probe in worktrees, compare, adopt`

### Task 7: `clicoder evolve` command and the probe runner

**Files:**
- Modify: `cmd/clicoder/main.go`; Create: `cmd/clicoder/evolve.go`, `cmd/clicoder/probe.go`; Modify: `cmd/clicoder/types.go`
- Test: `cmd/clicoder/evolve_test.go`
- Modify: `CLAUDE.md` (status: Plans 1–4 built), `README` not required.

**Interfaces:**
- Consumes: `evolve.Run`, `evolve.Rollback`, `evolve.ProbeSpec`, `config.LoadEvolve`; the existing `pin`, `hooks`, `openSession`.
- Produces:
  - `main`: `os.Args[1] == "evolve"` → `config.LoadEvolve(os.Args[2:])` → `runEvolve(ctx, ec, term, llm.NewAnthropic())`. Exit codes as for `run`.
  - `runEvolve` builds `evolve.Deps`:
    - `Provider`: the given provider.
    - `Confirm`: reads a line from the term; `y`/`yes` (case-insensitive) means yes.
    - `Out`: `term.Out`.
    - `Probe`: `probeRun(ec.Home)`.
  - It calls `evolve.Rollback` when `Rollback` is set.
  - `probeRun(home string) func(ctx context.Context, ps evolve.ProbeSpec) (string, error)`:
    - Loads the harness for `ps.Root`, and pins tools for a new session.
    - Hooks: loaded with the main root's trust (`hook.Load(home, ps.MainRoot)`), and the runner's `Dir` is `ps.Root`.
    - Opens a session in `ps.Root/.clicoder/sessions`.
    - Agent: `Approver` denies every prompt (`noAsk`); `Allow` = `allow` ∪ `test`; `Yes` false; model/effort from `ps`; no `TaskBudget`.
    - Sink: tool lines printed as `probe › <tool>`.
    - Runs one `Turn(ctx, ps.Task)`, closes the log and returns its path.

- [ ] **Step 1: Write the failing tests**
  - `TestEvolveEndToEnd`, with a temp git repo with a committed `a.txt`:
    - `run()` one turn with the fake provider (git state logged, Task 2).
    - Then `runEvolve` with `--yes --k 1 --budget 200k` and a fake provider scripted as: the reflect JSON (candidate `tools.md`), then the probe's reply with smaller usage than the baseline.
    - Afterwards: `tools.md` in the project layer is the candidate's; `git worktree list` has 1 line; `a.txt` is unchanged; `.clicoder/evolve/` has 1 probe log.
    - Then `runEvolve --rollback <old hash from output>`: `tools.md` is gone again (the layer had none before).
  - `TestEvolveNeedsGit`: a plain temp root → the error contains `git repository`.
  - `TestProbeDeniesAsk`: the probe runner's agent, given a fake model call `shell {"command":"curl x"}`, logs the result `denied by user`, and no prompt is read from stdin.
- [ ] **Step 2: Run** `go test ./cmd/... -run 'Evolve|Probe'`. Expected: FAIL.
- [ ] **Step 3: Implement.** `run.go` stays ≤ 250 lines; the probe wiring lives in `probe.go`.
- [ ] **Step 4: Run the full gate:** `golangci-lint fmt ./... && go generate ./... && go vet ./... && go test ./... && golangci-lint run && go run ./tools/archcheck ./...`. Expected: all pass, 0 issues, archcheck OK.
- [ ] **Step 5: Smoke test:**
  - `go install -trimpath -ldflags "-s -w" ./cmd/clicoder`.
  - `clicoder evolve --help` exits 0 and lists `--budget`.
  - `clicoder evolve --root <non-git scratch dir>` exits 1 with `git repository`.
- [ ] **Step 6: Commit** `feat(cmd): clicoder evolve command and isolated probe runner`
