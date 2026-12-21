# TUI Phase 4b Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `@path` attaches files to the message, `!cmd` runs a shell command from the input box, and the mouse
scrolls the transcript and opens tool blocks.

**Architecture:** Attachments and `!` run in `cmd/clicoder` (the backend may import `tool`; `tui` may not). The UI
sends `!cmd` to a new `Backend.Shell`, which reports it as a normal tool block and keeps the output for the next
turn's message. Mouse input is decoded in `tui` (SGR sequences on Unix, MOUSE_EVENT records on Windows) into
three new keys handled by `Update`.

**Tech Stack:** Go 1.25, stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-20-tui-design.md` §9.1 (mouse), §11 (`@`, `!`), §13 phase 4.
`/undo` (§10) is phase 4c, plan 11.

## Global Constraints

- Types only in types*.go / enums.go / ports.go / errors.go; file ≤ 250 lines, func ≤ 50 lines, ≤ 4 params,
  nesting ≤ 3, line ≤ 120, gocognit ≤ 15.
- `tui` must not import `agent`, `llm`, `tool`.
- Enum values are appended, never reordered; regenerate `key_string.go` with `stringer -type=Key`.
- `!`: the user typed it, so no permission ask; the harness `deny` list still applies.
- `!` output reaches the model at the start of the next message as `The user ran: <cmd>\n<output>`.
- `@`: `@path` at the start of the input or after whitespace; each that exists is attached with the same cut
  as the `read` tool; a directory attaches its file list.
- Mouse is on by default; `"mouse": false` in `~/.clicoder/config.json` turns it off. `/help` says how to copy.

## Review Focus

1. `@` of a path outside the project, of a FIFO, or of a huge file: refused, skipped, cut — never a hang.
2. `!` while a turn runs, `!` with no command, `!` with no backend: a notice, nothing runs.
3. `!` cancelled with Esc: the command is killed, its output is not sent to the model.
4. Mouse coordinates on conhost when the buffer is taller than the window: relative to the window.
5. Mouse off: the terminal is never asked for mouse input, so plain drag still selects text.

---

### Task 1: `@` attachments

**Files:**
- Create: `internal/tool/attach.go`, `internal/tool/attach_test.go`, `internal/tool/attach_unix_test.go`
- Modify: `cmd/clicoder/tuibackend.go` (Turn)

**Interfaces:**
- Produces: `tool.Attach(ctx context.Context, root, text string) string` — text with every attachment appended.

- [ ] **Step 1: Write the failing tests** in `attach_test.go`:
  - `TestAttachFile`: root with `a.go` = "x\ny\n"; `Attach(ctx, root, "look @a.go")` ==
    `"look @a.go\n\n<file path=\"a.go\">\n1\tx\n2\ty\n</file>"`.
  - `TestAttachTrailingPunct`: `"see @a.go."` attaches `a.go` once.
  - `TestAttachDir`: root with `d/x.txt`, `d/sub/`; `"@d"` appends `<dir path="d">\nsub/\nx.txt\n</dir>`.
  - `TestAttachSkips`: `"a@b.go"` (no space before `@`), `"@missing"`, `"@../outside"`, `"@"` → text unchanged.
  - `TestAttachOnce`: `"@a.go and @a.go"` attaches once.
  - `TestAttachCut`: a 500-line file attaches 180 lines and `[more lines: use offset 181]`.
  - `TestAttachFIFO` in `attach_unix_test.go` (`//go:build unix`): `@p` of a FIFO returns at once, unchanged.
- [ ] **Step 2: Run** `go test ./internal/tool -run TestAttach` — Expected: FAIL (undefined: Attach).
- [ ] **Step 3: Implement `Attach`.** Words via `strings.Fields`; a word starting with `@` and longer than 1 is a
  path; if it does not exist try it with `.,;:!?)'"` trimmed from the right. Resolve with `Resolve(root, p)`
  (refuses outside root). `os.Stat`: a directory → `os.ReadDir` names sorted, dirs with `/`, at most 200 then
  `… N more`; a regular file → `Read{Root: root}.Run(ctx, {"path": p})`; anything else, or an error, is
  skipped. Each block: `\n\n<file path="P">\n` + content + `</file>` (`<dir …>` for a directory); P as typed.
- [ ] **Step 4: Wire it:** in `tuiBackend.Turn`, `msg := agent.ModeNote(...) + tool.Attach(ctx, b.cfg.Root, text)`.
- [ ] **Step 5: Run** `go test ./internal/tool ./cmd/clicoder` — Expected: PASS.
- [ ] **Step 6: Commit** `feat: @ attaches files to the message`.

### Task 2: `!` in the UI

**Files:**
- Modify: `internal/tui/ports.go` (Backend), `internal/tui/types.go` (Effect), `internal/tui/app.go` (submit),
  `internal/tui/turn.go` (runEffects/startTurn), `internal/tui/turn_test.go` (fakeBackend)
- Create: `internal/tui/bang_test.go`

**Interfaces:**
- Produces: `Backend.Shell(ctx context.Context, cmd string, emit func(AgentEvent)) TurnEnd`;
  `Effect.Shell string` (the command to run).

- [ ] **Step 1: Write the failing tests** in `bang_test.go`:
  - `TestBangSubmit`: HasAI, input `!go test ./...` + Enter → `Effect.Shell == "go test ./..."`, `Turn == ""`,
    `Busy`, no `EntryUser` added, input empty, history holds `!go test ./...`.
  - `TestBangBusy`: Busy → notice `busyNotice`, no effect, input kept.
  - `TestBangEmpty`: `!  ` → notice `type a command after !`, input kept.
  - `TestBangNoBackend`: HasAI false → an `EntryErr` `! needs the AI backend`, input sent.
  - `TestBangRuns` (run loop, fakeBackend with a `shell` func that emits AgentTool/AgentToolEnd for "shell"):
    the transcript ends with a done `Bash` block.
- [ ] **Step 2: Run** `go test ./internal/tui -run TestBang` — Expected: FAIL.
- [ ] **Step 3: Implement.** In `submit`, after the slash command check: text starting with `!` → `bang(s, text)`.
  `runEffects` starts a turn also for `ef.Shell != ""`; `startTurn` calls `l.backend.Shell(tctx, ef.Shell, emit)`.
  `fakeBackend` gains a `shell` func field and `Shell` method.
- [ ] **Step 4: Run** `go test ./internal/tui` — Expected: PASS.
- [ ] **Step 5: Commit** `tui: ! runs a shell command`.

### Task 3: `!` in the backend

**Files:**
- Modify: `cmd/clicoder/tuibackend.go` (Shell, Turn prefix, Reset), `cmd/clicoder/types.go` (field `ran []string`)
- Create: `cmd/clicoder/tuibang_test.go`

**Interfaces:**
- Consumes: `Backend.Shell` (Task 2), `tool.Attach` (Task 1).

- [ ] **Step 1: Write the failing tests** in `tuibang_test.go`:
  - `TestBackendShell`: `Shell(ctx, "echo hi", emit)` emits AgentTool (Tool `shell`, input `{"command":"echo hi"}`)
    then AgentToolEnd with Text containing `hi`, Err false; it opens no session (`b.a == nil`).
  - `TestBackendShellDeny`: harness `deny: ["rm *"]` in a temp project → `rm x` emits AgentToolEnd Err with
    `denied by the deny list`; nothing is kept for the next turn.
  - `TestBackendShellPrefix`: after `Shell("echo hi")`, the next Turn's logged user message starts with
    `The user ran: echo hi\nexit 0\nhi` and the turn after it does not.
  - `TestBackendShellCancel`: a cancelled ctx → TurnEnd Note `[cancelled]`, nothing kept.
  - `TestBackendResetDropsRan`: Shell then Reset → the next turn has no prefix.
- [ ] **Step 2: Run** `go test ./cmd/clicoder -run 'TestBackendShell|TestBackendReset'` — Expected: FAIL.
- [ ] **Step 3: Implement `(b *tuiBackend) Shell`.** Lock `b.mu`, set `b.emit`. Deny from
  `harness.Load(b.cfg.Home, b.cfg.Root)` `.Settings.Deny` through
  `agent.Decide(agent.Config{Deny: deny, Mode: model.PermBypass}, "shell", in) == agent.DecideDeny`. Run
  `tool.Shell{Root: b.cfg.Root}.Run(ctx, in)`; id `user-<n>`. Keep `"The user ran: " + cmd + "\n" + out` in
  `b.ran` only when it ran and ctx is not done. Turn: `ModeNote + strings.Join(b.ran, "\n\n") + "\n\n" + tool.Attach(…)`
  when `b.ran` is not empty; clear `b.ran` once `logged`. `endSession` clears `b.ran`.
- [ ] **Step 4: Run** `go test ./cmd/clicoder` — Expected: PASS.
- [ ] **Step 5: Commit** `feat: ! output goes with the next message`.

### Task 4: Mouse input

**Files:**
- Modify: `internal/tui/enums.go` (keys), `internal/tui/key_string.go` (regenerated), `internal/tui/types.go`
  (`Event.X, Y`), `internal/tui/decode.go` (SGR), `internal/tui/records.go` (`toMouse`),
  `internal/tui/term_windows.go`, `internal/tui/term_unix.go`, `internal/tui/term_other.go`,
  `internal/tui/run.go` (`openConsole(mouse)`), `internal/tui/types.go` (`Options.Mouse`)
- Create: `internal/tui/mouse_test.go`

**Interfaces:**
- Produces: `KeyWheelUp`, `KeyWheelDown`, `KeyClick` (appended after `KeyResize`); `Event.X, Event.Y`
  (0-based cell); `toMouse(d [16]byte, left, top int) (Event, bool)`; `openConsole(mouse bool)`;
  `Options.Mouse bool`.

- [ ] **Step 1: Write the failing tests** in `mouse_test.go`:
  - `TestDecodeSGRMouse`: `ESC[<64;10;5M` → WheelUp X 9 Y 4; `ESC[<65;1;1M` → WheelDown; `ESC[<0;3;2M` →
    Click X 2 Y 1; `ESC[<0;3;2m` (release) and `ESC[<35;3;2M` (motion) → no event; nothing left over.
  - `TestToMouse`: a wheel record with button state high word +120 → WheelUp, −120 → WheelDown; flags 0 and
    button 1 → Click at (X−left, Y−top); flags 1 (moved), 2 (double) or button 0 → false.
- [ ] **Step 2: Run** `go test ./internal/tui -run 'TestDecodeSGRMouse|TestToMouse'` — Expected: FAIL.
- [ ] **Step 3: Implement.** SGR in `csiEvent` before the `csiKeys` check: params starting `<`, final `M`; button
  with bits 4|8|16 cleared: 0 → Click, 64 → WheelUp, 65 → WheelDown, else none. Windows: `Read` decodes
  `mouseEvent` (2) records with `toMouse(rec.Data, left, top)` (window origin from the last `Size` call) and
  appends them after the key events; `raw()` adds `0x10` when mouse is on. Unix: on raw and on Resume write
  `ESC[?1000h ESC[?1006h` when mouse is on; `leaveExtra` always ends with `ESC[?1006l ESC[?1000l`.
  `Options.Mouse` reaches `openConsole`.
- [ ] **Step 4: Run** `go test ./internal/tui` and `GOOS=linux go vet ./internal/tui` — Expected: PASS.
- [ ] **Step 5: Commit** `tui: decode mouse input`.

### Task 5: Mouse actions, config, docs

**Files:**
- Modify: `internal/tui/app.go` (dispatch), `internal/tui/transcript.go` (`wheel`, `entryAt`),
  `internal/tui/helpview.go`, `internal/config/types.go` (`File.Mouse *bool`), `cmd/clicoder/tui.go`
  (`Options.Mouse`), `README.md`, `CLAUDE.md`, `docs/superpowers/backlog.md`
- Create: `internal/tui/mouseact_test.go`

**Interfaces:**
- Consumes: Task 4's keys and `Event.X, Y`.
- Produces: `wheel(s State, n int) State` (n rows, negative is up); `entryAt(s State, y int) int` (−1: none).

- [ ] **Step 1: Write the failing tests** in `mouseact_test.go`:
  - `TestWheelScrolls`: a 100-row transcript following → WheelUp → `Follow` false, `Top == bottom-3`;
    WheelDown back to the bottom → `Follow` true.
  - `TestClickOpensTool`: a transcript with a user entry and a tool entry; a Click on a row of the tool block
    toggles its `Open`; a second click closes it; a click on the user entry or on the input box changes nothing.
  - `TestClickScrolled`: scrolled up (Follow false, Top > 0): the click maps through Top.
  - `TestConfigMouse` (in `internal/config`): `{"mouse":false}` → `*File.Mouse == false`; missing → nil; a save
    keeps it.
  - `TestTUIOptionsMouse` (cmd): no key → `Options.Mouse` true; `false` → false.
- [ ] **Step 2: Run** the tests — Expected: FAIL.
- [ ] **Step 3: Implement.** In `update`, before the dialog keys: WheelUp/Down → `wheel(s, ∓3)` (the welcome
  screen ignores them); Click → `entryAt` and toggle `Open` of an `EntryTool` (copy `s.Log` first). `entryAt`
  uses the same start row as `drawMessages`. `scrollKey`'s clamp moves into `wheel` so both share it. Help
  row `{"mouse", "wheel scrolls, click opens a tool block; shift+drag selects to copy"}`.
- [ ] **Step 4: Run** the full gate (14 `ok`), then the WSL tests for `tui` and `cmd/clicoder`.
- [ ] **Step 5: Docs.** README: `@`, `!`, mouse, `"mouse": false`. CLAUDE.md status: phase 4b built, next 4c
  (`/undo`). Backlog: Next up, and a measured line (release size, idle RAM, `BenchmarkFirstFrame`, a conhost run
  with a temp home: `!echo hi` shows a Bash block, wheel and click do nothing harmful).
- [ ] **Step 6: Commit** `tui: mouse scrolls and opens tool blocks` and `docs: phase 4b`.
