# TUI Phase 4c (`/undo`) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `/undo` restores the files the last turn changed, drops that turn from what the model sees, and puts the
turn's text back in the input box; each further `/undo` goes back one more turn.

**Architecture:** Before `edit`/`write` runs, the agent logs the file's old content as a `KindFileBefore` event.
`/undo` appends `KindRewind{Turn}`; `session.Derive` skips every rewound turn, so the log stays append-only and
the history before the turn (the cached prefix) is unchanged. A pure `session.PlanUndo` reads the log (and the
logs of the turn's subagents) and says which files to restore; `tool.Restore` writes them; the backend checks for
files changed since, and the UI asks before it overwrites them.

**Tech Stack:** Go 1.25, stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-20-tui-design.md` §10 (`/undo` and its details).

## Global Constraints

- Types only in types*.go / enums.go / ports.go / errors.go; file ≤ 250 lines, func ≤ 50, ≤ 4 params, nesting ≤ 3,
  line ≤ 120, gocognit ≤ 15. `tool` must not import `session` (siblings): shared DTOs go in `model`.
- Event kinds are persisted: append `KindFileBefore`, `KindRewind` after `KindGit`; regenerate `eventkind_string.go`.
- Files over 1 MiB (or unreadable) are not kept: their event says so, and `/undo` reports it cannot restore them.
- `KindRewind{Turn N}` means "drop turn N"; rewinds add up, they never nest. Turn N = the N-th `KindUser` event of
  the log, counting rewound ones; its span runs to the next `KindUser` event.
- A `KindCompaction` after turn N's `KindUser` event refuses: `cannot undo past a compaction`.
- Shell commands are not undone: when the turn ran one, the confirmation says so. Files changed since the turn
  (by the user or `!`) are listed; the user continues (overwrite) or cancels.
- Subagent edits in the turn are undone too, read from the child log a `KindSubagent` link in the span names.
- `docs/session-log.md` documents both new events.

## Review Focus

1. Undo twice: the second undo must restore the turn before, and a file the first undo restored is not reported
   as "changed since".
2. A turn whose `edit` failed or was denied: nothing logged or a no-op restore — never a wrong restore.
3. Resume (`clicoder resume`, REPL) of a log with rewinds: the rewound turns stay out of the history.
4. A binary file overwritten by `write`: restored byte for byte (content is base64 in JSON, never a string).
5. `/undo` while a turn runs, before any turn, and twice past the first turn: a notice, nothing restored.

---

### Task 1: Log events and Derive

**Files:**
- Modify: `internal/model/types.go` (`FileBefore`), `internal/session/enums.go`, `eventkind_string.go`,
  `internal/session/types.go` (`Event.File`, `Event.Rewind`, `Rewind`), `internal/session/derive.go`,
  `docs/session-log.md`
- Create: `internal/session/rewind_test.go`

**Interfaces:**
- Produces: `model.FileBefore{Path string; Content []byte; Existed, Skipped bool}` (Path absolute; Skipped: over
  1 MiB or unreadable); `session.KindFileBefore`, `session.KindRewind`; `session.Rewind{Turn int; Paths []string}`;
  `Event.File *model.FileBefore`, `Event.Rewind *Rewind`; `turnRewound(evs) func(i int) bool` (unexported: event
  i belongs to a rewound turn).

- [ ] **Step 1: Write the failing tests** in `rewind_test.go`:
  - `TestDeriveSkipsRewound`: log user1, asst1, user2, system env, asst2 tool_use, tool results, asst2b,
    rewind{2} → Derive == [user1, asst1]; `LoggedCount` == 2.
  - `TestDeriveRewindsAddUp`: three turns, rewind{3}, rewind{2} → only turn 1; a later user4 → turn 1 + user4.
  - `TestFileBeforeRoundTrip`: an event with `Content` holding `\xff\x00` written by `Writer` and read back is equal
    byte for byte; FileBefore and Rewind events are never replayed.
- [ ] **Step 2: Run** `go test ./internal/session -run 'Rewind|FileBefore'` — Expected: FAIL (undefined).
- [ ] **Step 3: Implement.** One pass finds rewound turn numbers; Derive and LoggedCount count `KindUser` events
  and skip replayed events of a rewound turn.
- [ ] **Step 4: Run** `go test ./internal/session ./cmd/clicoder` — Expected: PASS.
- [ ] **Step 5: Commit** `session: file-before and rewind events`.

### Task 2: PlanUndo

**Files:**
- Create: `internal/session/undo.go`, `internal/session/undo_test.go`
- Modify: `internal/session/types.go` (`Undo`, `UndoFile`), `internal/session/errors.go`

**Interfaces:**
- Consumes: Task 1.
- Produces: `PlanUndo(evs []Event, child func(id string) ([]Event, error)) (Undo, error)`;
  `Undo{Turn int; Text string; Files []UndoFile; Shell bool}`; `UndoFile{Before model.FileBefore; Since time.Time}`
  (Since: when the file last had the content the turn left: the turn's end, or a later rewind that restored it);
  `ErrNothingToUndo`, `ErrPastCompaction` ("cannot undo past a compaction").

- [ ] **Step 1: Write the failing tests** in `undo_test.go`:
  - `TestPlanUndoLastTurn`: two turns; turn 2 has FileBefore a (v1), FileBefore a (v2), FileBefore b → Turn 2,
    Files [a v1, b] (first state per path, in log order), Text = turn 2's user text, Since = turn 2's TurnEnd At.
  - `TestPlanUndoSkipsRewound`: turns 1, 2 and rewind{2, Paths [a]} → Turn 1; a file of turn 1 named in that
    rewind gets Since = the rewind's At.
  - `TestPlanUndoNothing`: no user event, or every turn rewound → `ErrNothingToUndo`.
  - `TestPlanUndoCompaction`: a compaction after turn 2's user event → `ErrPastCompaction`; a compaction before
    turn 2's user event (start of turn 2) → turn 2 is fine.
  - `TestPlanUndoShell`: a `shell` tool_use in the span → Shell; also one only in the child log.
  - `TestPlanUndoSubagent`: a KindSubagent link in the span → the child's FileBefore events come in at the link's
    place; a child read error is returned.
- [ ] **Step 2: Run** `go test ./internal/session -run PlanUndo` — Expected: FAIL.
- [ ] **Step 3: Implement** `PlanUndo` (pure; the only IO is `child`). Since: the span's last TurnEnd At (else
  its last event's), raised to the At of any later rewind whose Paths hold the path.
- [ ] **Step 4: Run** `go test ./internal/session` — Expected: PASS.
- [ ] **Step 5: Commit** `session: plan an undo`.

### Task 3: Snapshot before edit and write

**Files:**
- Create: `internal/tool/snapshot.go`, `internal/tool/snapshot_test.go`, `internal/agent/snapshot_test.go`
- Modify: `internal/agent/types.go` (`Agent.Snapshot`), `internal/agent/step.go` (runCall),
  `internal/agent/task.go` (child inherits), `cmd/clicoder/run.go` (wire)

**Interfaces:**
- Produces: `tool.Snapshot(root, name string, input json.RawMessage) (model.FileBefore, bool)` (false: not edit or
  write, bad input, path outside root); `Agent.Snapshot func(name string, input json.RawMessage)
  (model.FileBefore, bool)` (nil: none).

- [ ] **Step 1: Write the failing tests:**
  - `TestSnapshot` (tool): existing file → Existed, Content, absolute Path; missing → !Existed; 1 MiB + 1 file →
    Skipped, no Content; a directory → Skipped; `read` or `../x` → false.
  - `TestRunCallLogsFileBefore` (agent): an edit call that runs → a KindFileBefore event logged before the
    tool ran (the fake tool sees it in the log); a denied call (plan mode) logs none; a read call logs none.
  - `TestChildInheritsSnapshot` (agent): the task child agent has the parent's Snapshot.
- [ ] **Step 2: Run** `go test ./internal/tool ./internal/agent -run 'Snapshot|FileBefore'` — Expected: FAIL.
- [ ] **Step 3: Implement.** In `runCall`, after `find` and before `Run`: when `a.Snapshot` gives a record, append
  it as `KindFileBefore` and flush; a log error fails the call (`cannot keep the file for /undo: …`). Wire in
  `build`: `Snapshot: func(n, in) { return tool.Snapshot(cfg.Root, n, in) }`.
- [ ] **Step 4: Run** `go test ./internal/tool ./internal/agent ./cmd/clicoder` — Expected: PASS.
- [ ] **Step 5: Commit** `agent: keep a file's content before edit and write`.

### Task 4: Restore and Changed

**Files:**
- Create: `internal/tool/restore.go`, `internal/tool/restore_test.go`

**Interfaces:**
- Produces: `tool.Restore(fb model.FileBefore) error` (Existed: write Content back, folders made, mode kept;
  !Existed: remove; Skipped: `ErrNotKept`); `tool.Changed(path string, since time.Time) bool` (gone, or modified
  after since).

- [ ] **Step 1: Write the failing tests:** `TestRestoreWrites` (bytes `\xff\x00a` back exactly), `TestRestoreRemoves`
  (a file the turn created is removed; already gone is fine), `TestRestoreSkipped` (`ErrNotKept`),
  `TestChanged` (mtime before since → false; after → true; missing → true).
- [ ] **Step 2: Run** `go test ./internal/tool -run 'Restore|Changed'` — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/tool` — Expected: PASS.
- [ ] **Step 5: Commit** `tool: restore a file`.

### Task 5: Backend Undo

**Files:**
- Create: `cmd/clicoder/tuiundo.go`, `cmd/clicoder/tuiundo_test.go`
- Modify: `internal/tui/ports.go` (Backend.Undo), `internal/tui/enums.go` (`AgentUndoAsk`, `AgentUndone`),
  `cmd/clicoder/tuibackend.go` (remember each logged turn's typed text and mode), `cmd/clicoder/types.go`,
  `internal/tui/turn_test.go` (fakeBackend)

**Interfaces:**
- Consumes: Tasks 1–4.
- Produces: `Backend.Undo(ctx context.Context, force bool, emit func(AgentEvent)) TurnEnd`. Without force, when
  there is something to warn about it emits `AgentUndoAsk` with `List` (lines: `changed since: <rel path>`,
  `cannot restore (over 1 MiB): <rel path>`, `shell commands of this turn are not undone`) and changes nothing.
  Done, it emits `AgentUndone` with `Text` = the turn's typed text (the logged text when not remembered).

- [ ] **Step 1: Write the failing tests** in `tuiundo_test.go` (fake provider replies with an edit tool call):
  - `TestUndoRestores`: turn edits f.txt → Undo → f.txt is back, AgentUndone Text == the typed text, the log has
    KindRewind{1}, `b.a.History` is empty again, a next turn's request has no trace of turn 1.
  - `TestUndoTwice`: two turns editing f.txt → Undo, Undo → f.txt as before turn 1, no AgentUndoAsk.
  - `TestUndoAsksWhenChanged`: after the turn, f.txt is rewritten (mtime later) → AgentUndoAsk lists
    `changed since: f.txt`, file untouched; Undo(force) restores it.
  - `TestUndoShellWarns`: a turn with a shell call → AgentUndoAsk with the shell line.
  - `TestUndoNothing`: before any turn → Note `nothing to undo`; after a `/compact` → `cannot undo past a compaction`.
  - `TestUndoModeNote`: a plan-mode turn undone → the next plan-mode turn carries the plan note again.
- [ ] **Step 2: Run** `go test ./cmd/clicoder -run TestUndo` — Expected: FAIL.
- [ ] **Step 3: Implement** `(b *tuiBackend) Undo`: read the session log, `PlanUndo` (children from the sessions
  dir), warnings via `tool.Changed`, then `tool.Restore` each, append `KindRewind{Turn, Paths}`, flush,
  `b.a.History = session.Derive(evs + rewind)`, pop the remembered turn (`b.turns`, `b.last`).
- [ ] **Step 4: Run** `go test ./cmd/clicoder ./internal/tui` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: undo the last turn`.

### Task 6: `/undo` in the UI, docs

**Files:**
- Modify: `internal/tui/commands.go` (Phase 0), `internal/tui/actions.go`, `internal/tui/types.go` (`Effect.Undo`,
  `Effect.Force`, `State.Confirm`), `internal/tui/turn.go`, `internal/tui/agentev.go`, `internal/tui/chat.go`,
  `internal/tui/askview.go` (draw), `README.md`, `CLAUDE.md`, `docs/superpowers/backlog.md`
- Create: `internal/tui/undo_test.go`

**Interfaces:**
- Consumes: Task 5's events. `State.Confirm []string`: the undo warnings shown, nil when none.

- [ ] **Step 1: Write the failing tests** in `undo_test.go`:
  - `TestUndoCommand`: `/undo` + Enter with HasAI → `Effect.Undo`, Busy; busy → busyNotice; no AI → notice.
  - `TestUndoConfirm`: AgentUndoAsk → Confirm shown (lines drawn above the input, `enter undo anyway · esc cancel`);
    Enter → Effect{Undo, Force}, Confirm nil, Busy; Esc → Confirm nil, no effect.
  - `TestUndone`: AgentUndone{Text "fix it"} → input "fix it", transcript entries from the last user entry on are
    gone.
- [ ] **Step 2: Run** `go test ./internal/tui -run 'TestUndo'` — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the full gate (14 `ok`) and the WSL tests for `session`, `tool`, `agent`, `tui`, `cmd`.
- [ ] **Step 5: Docs.** README `/undo`; CLAUDE.md status (phase 4 done; next phase 5); backlog Next up and a
  measured line (conhost run with a temp home: `/undo` before any turn says `nothing to undo`).
- [ ] **Step 6: Commit** `tui: /undo` and `docs: phase 4c`.
