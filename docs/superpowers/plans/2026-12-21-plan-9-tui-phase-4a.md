# TUI phase 4a: tool blocks, diff, permission dialog — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Tool calls show as blocks with their result (`✓`/`✗`, output on Ctrl+O, a colored diff for edits), and the
y/n row becomes the spec's permission dialog (allow once / always this session / deny with a reason). Two tools are
added: `write` and `glob`.

**Architecture:** `agent` reports tool calls with their id and end (`Sink.OnToolEnd`) and takes a richer answer from
`Approver` (`model.Approval`); "always" grants live in the agent, shared with subagents, checked under the ask lock.
`tool.Preview` gives an edit's or write's before/after text; `tui` turns it into a compact diff once, when the call
arrives, and keeps it in the transcript entry. Phase 4b (later plan): `@` attachments, `!` shell, `/undo`, mouse.

**Tech Stack:** Go 1.25, stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-20-tui-design.md` §5.2 (tool blocks), §9.2 (permission dialog), §13 phase 4;
`2026-12-20-tui-modes-layout-design.md` §2 (modes decide when to ask).

## Global Constraints

- Tool block: one row `▸ <Name> <main arg>`, `✓`/`✗` at the end when done. Display names: `Read`, `Write`, `Edit`,
  `Glob`, `Grep`, `Bash`, `List`, `Skill`, `Task`. Ctrl+O opens `▾` the latest tool block; again: all. Open shows the
  output, at most 200 lines, then `… N more lines`.
- `Edit`/`Write` open shows a colored diff (`+` green, `-` red, the file's line numbers, 2 lines of context); these
  blocks are **open by default**, others closed.
- Permission dialog right above the input box, the input locked: title `<Name> <arg>`, preview (Edit/Write: the
  diff; Bash: the full command), then `1 Allow once`, `2 Always allow edits this session` (shell:
  `2 Always allow <first two words>* this session`), `3 Deny  (tab: add a reason)`. Keys `1/2/3`, `↑↓`+Enter; Esc =
  Deny. A reason goes to the model in the tool result.
- "Always": edits = every `edit`/`write` this session; shell = pattern `<first two words of the command>*`, still
  subject to `Decide`'s safe-character and dangerous-flag checks. Session only, never written to a file.
- Asks follow the permission mode (ask / auto-edit / plan / bypass); `deny` blocks first; the REPL and `evolve`'s
  probe keep their behavior (REPL: y/N; probe: always no).
- Project rules: types only in `types.go`/`enums.go`/`ports.go`/`errors.go` (split `types_x.go` over 250 lines);
  file ≤ 250 lines, func ≤ 50, params ≤ 4, nesting ≤ 3, line ≤ 120, gocognit ≤ 15; `tui` never imports `agent`,
  `llm` or `tool`; same-level packages never import each other.

## Calls made in this plan (the spec is silent or this is cheaper)

- **One `glob` tool instead of `glob` + `list`**: every tool definition costs tokens on every request (a project
  goal); `glob` with `dir/*` lists a directory. `list` is not added. Default `harness.json` tools gain `write` and
  `glob`; resumed sessions keep their pinned tool list.
- "Always" granted inside a subagent lasts for the whole session too (the grants are shared with subagents).
- A shell command that fails `safeCommand` gets no "always" option (only 1 and 3).
- The diff is computed once when the call arrives and stored as compact text in the entry (the transcript row cache
  keys on entries; storing whole files would hash megabytes per frame). Files over 1 MiB get no preview
  (`(no preview: file over 1 MiB)`). The middle part that differs is diffed by LCS only up to 2 000 lines on each
  side; above that it shows as all removed then all added.
- Ctrl+O: if the latest tool block is closed, open it; else if any block is closed, open all; else close all.
- The REPL ignores tool ends (unchanged output).

## Review Focus

- A command with control characters or a pasted multi-line command in the dialog must show escaped, not let the
  terminal interpret it — Task 5 `TestAskDialogEscapesCommand`.
- "Always allow `git push*`" must not override `deny` (deny is checked before asking) and a granted pattern must not
  run a later command with `;`/`&&` chaining a different program — Task 2 `TestGrantKeepsSafety`.
- Parallel tool calls asking at once: answers go to the right call, grants apply to the ones still waiting — Task 2
  `TestGrantAppliesToWaitingCall`.
- A tool end for an id the transcript does not have (a subagent's after `/clear`) is ignored — Task 4
  `TestToolEndUnknownID`.
- Typing fast when the dialog appears must not pick an option (the existing 500 ms grace) — Task 5
  `TestAskDialogGrace`.

---

### Task 1: `write` and `glob` tools, previews

**Files:**
- Create: `internal/tool/write.go`, `internal/tool/globtool.go`, `internal/tool/preview.go`, tests
  `write_test.go`, `globtool_test.go`, `preview_test.go`
- Modify: `internal/tool/types.go` (`writeArgs{Path, Content string}`, `globArgs{Pattern, Path string}`, `Set.Write`,
  `Set.Glob`), `internal/tool/guard.go` (`NewSet`), `cmd/clicoder/prefix.go` (tool list),
  `internal/harness/default/harness.json` (tools + `write`, `glob`), `internal/agent/policy.go` (`write` decided like
  `edit`), `internal/tui/agentev.go` (`toolNames["write"] = "Write"`)

**Interfaces:**
- Produces:
  - `tool.Write{Root string}` — spec name `write`, description `Write a whole file, creating it and its directories
    if needed.` schema `{path, content}` both required; refuses protected paths like `edit`; result
    `wrote <path> (<n> lines)`; keeps CRLF when the existing file uses it.
  - `tool.Glob{Root string}` — spec name `glob`, description `List files matching a glob (*.go at any depth,
    src/**/*.go by path); dir/* lists a directory.` schema `{pattern (required), path}`; uses `globMatch` and
    `skipDirs`; sorted slash paths, at most 500 then `… N more`.
  - `func Preview(root, name string, input json.RawMessage) (path, before, after string, ok bool)` — `edit`: the
    file, and the file with the one replacement applied (create: before ""); `write`: the file (or "") and content;
    other tools, bad input, a file over 1 MiB or an edit whose old text is not found once: `ok == false`.
  - `Decide(cfg, "write", …)` returns what `Decide(cfg, "edit", …)` returns.

- [ ] **Step 1: Failing tests** (`t.TempDir()`):
  - `TestWriteCreatesAndOverwrites`: new nested path → file content, `wrote a/b.txt (2 lines)`; overwrite works;
    `.git/config` → `ErrProtected`; CRLF file stays CRLF.
  - `TestGlobTool`: files `a.go`, `sub/b.go`, `sub/c.txt`, `.git/x.go` → `*.go` gives `a.go\nsub/b.go`; `sub/*`
    gives `sub/b.go\nsub/c.txt`; no match → `no files match`.
  - `TestPreviewEdit`: file `x\ny\n`, edit old `y` new `z` → before `x\ny\n`, after `x\nz\n`, ok; old not found →
    !ok; `write` new file → before "", after content; `read` → !ok.
  - `TestDecideWrite` (agent): ask mode → `DecideAsk`; auto-edit → `DecideRun`; plan → `DecideReadOnly`.
- [ ] **Step 2:** `go test ./internal/tool/ ./internal/agent/` → FAIL.
- [ ] **Step 3:** Implement; register in `prefix.go` and `NewSet`; add to default `harness.json`.
- [ ] **Step 4:** `go test ./...` → PASS (fix tests that pin the default tool list or prefix hash only where the
  change is the new tools).
- [ ] **Step 5:** Commit `tool: write and glob; previews of edits and writes`.

### Task 2: agent — tool ids and ends, approvals with grants and reasons

**Files:**
- Modify: `internal/model/types.go` (`Approval`), `internal/agent/ports.go`, `internal/agent/types.go` (`grants`,
  `Agent.grants *grants`), `internal/agent/step.go`, `internal/agent/policy.go` (`ShellPattern`, grant check),
  `internal/agent/task.go` (child shares grants; `childSink.OnToolEnd`), `internal/ui/printer.go`,
  `internal/ui/prompt.go`, `cmd/clicoder/probe.go`, `cmd/clicoder/tuibackend.go` (temporary: bool reply mapped to
  `Approval{Allow}`), all test fakes
- Create: `internal/agent/grants.go`, `internal/agent/grants_test.go`

**Interfaces:**
- Produces:
  - `model.Approval{Allow, Always bool; Reason string}`.
  - `Approver.Approve(ctx, name string, input json.RawMessage) (model.Approval, error)`.
  - `Sink.OnTool(id, name string, input json.RawMessage)`, `Sink.OnToolEnd(id, out string, isErr bool)` — `runOne`
    calls `OnToolEnd` once per call with the result text the model gets (refusals included).
  - `func ShellPattern(command string) string` — `<first two words>*` (one word: `<word>*`), `""` when
    `!safeCommand(command)`.
  - In `ask`, under `askMu`: a call covered by a grant runs without asking; an `Always` answer records a grant
    (edits for `edit`/`write`; `ShellPattern` for `shell` when non-empty). Shell grants match with the same rule as
    `allow` (`safeCommand && matchAny`).
  - Refusal text: `denied by user` or `denied by user: <reason>`.
- [ ] **Step 1: Failing tests** in `grants_test.go` (fake Approver, fake tools as in existing agent tests):
  - `TestAlwaysEditsSkipsLaterAsks`: two edit calls in two steps, first answer `{Allow, Always}` → one ask in total.
  - `TestAlwaysShellPattern`: `npm test -- -run X` answered Always → a later `npm test` runs without asking, `npm
    publish` asks.
  - `TestGrantKeepsSafety`: Always on `git stash list` grants `git stash*`; a later `git stash list; rm x` still
    asks (unsafe characters); with deny `git *push*`, `git push` is refused without an ask even after an Always on
    `git push --dry-run` was never possible (deny comes first: the push was never asked, so never granted).
  - `TestGrantAppliesToWaitingCall`: two parallel shell calls `go test ./a` and `go test ./b`; first ask answered
    Always → the second runs without asking.
  - `TestDenyReason`: Approval `{Reason: "use go vet"}` → tool result `denied by user: use go vet`, IsError.
  - `TestToolEnds`: a run with read (ok) and an unknown tool → `OnToolEnd` with the call ids, `isErr` false/true.
  - `TestSubagentSharesGrants`: Always inside a `task` call covers the parent's later edit.
  - `TestShellPattern`: `npm test -- -x` → `npm test*`; `ls` → `ls*`; `a; b` → `""`.
- [ ] **Step 2:** `go test ./internal/agent/` → FAIL.
- [ ] **Step 3:** Implement; update every implementation and fake to the new signatures.
- [ ] **Step 4:** `go test ./...` → PASS.
- [ ] **Step 5:** Commit `agent: tool ends, approvals with session grants and reasons`.

### Task 3: tui diff

**Files:**
- Create: `internal/tui/diff.go`, `internal/tui/diff_test.go`

**Interfaces:**
- Produces:
  - `func diffText(before, after string) string` — rows `<op><num>\t<text>\n`, op `' '` context (new line number),
    `'-'` removed (old number), `'+'` added (new number), `'~'` a gap between hunks (no number); 2 context lines; equal
    inputs → `""`. Common prefix and suffix lines are trimmed before an LCS on the middle (≤ 2 000 lines each side;
    above: all `-` then all `+`). CRLF is read as LF.
  - `func diffRows(diff string, w int) []mdLine` — number right-aligned in the width of the largest number, then
    `-`/`+`/space, then the text cut to fit; `-` rows `colRed`, `+` rows `colGreen`, context `colGray` numbers and
    white text, `~` a gray `⋮`.
- [ ] **Step 1: Failing tests**:
  - `TestDiffTextEdit`: before lines `1..10`, line 5 → `five` → rows: ` 3`, ` 4`, `-5 5`, `+5 five`, ` 6`, ` 7`.
  - `TestDiffTextHunks`: changes at lines 2 and 20 of 30 → one `~` row between hunks.
  - `TestDiffTextCreate`: before "" after `a\nb\n` → `+1 a`, `+2 b`.
  - `TestDiffTextEqual` → `""`; `TestDiffTextCRLF`: `a\r\nb\r\n` vs `a\nc\n` → `-2 b`, `+2 c`.
  - `TestDiffTextBigMiddle`: 3 000 changed lines → completes in < 1 s; first row `-`.
  - `TestDiffRows`: widths, colors, a long line cut to `w`.
- [ ] **Step 2:** `go test ./internal/tui/ -run Diff` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** PASS.
- [ ] **Step 5:** Commit `tui: line diff`.

### Task 4: tool blocks with results, Ctrl+O

**Files:**
- Modify: `internal/tui/types.go` / `types_ai.go` (`AgentEvent.ID`, `Before`, `After`, `Preview bool`, `Err bool`;
  `Entry.ID`, `Done`, `Failed`, `Open bool`, `Out`, `Diff string`), `enums.go` (`AgentToolEnd`), `agentev.go`,
  `transcript.go` (tool rows), `app.go` or `chat.go` (Ctrl+O), `helpview.go` (Ctrl+O in help),
  `cmd/clicoder/tuibackend.go` (`OnTool` sends id + `tool.Preview`; `OnToolEnd`)
- Create: `internal/tui/toolblock.go`, `internal/tui/toolblock_test.go`

**Interfaces:**
- Produces:
  - `AgentTool` carries `ID`, and for edit/write `Before`, `After`, `Preview: true`; `OnAgent` stores
    `Diff: diffText(Before, After)` (or `(no preview: file over 1 MiB)` text when the backend says no preview for an
    edit/write) and `Open: true` for Write/Edit.
  - `AgentToolEnd{ID, Text, Err}` sets `Done`, `Failed`, `Out` on the entry with that ID (searching from the end);
    unknown id → ignored.
  - Row: `▸`/`▾`, name bold, arg gray, then ` ✓` green or ` ✗` red when done. Open: the diff rows (indented 4), or
    the output: first 200 lines gray, then `… N more lines`; a failed Edit/Write shows its error line under the diff.
  - `func ctrlO(s State) State` per the plan's call; Ctrl+O while an ask waits does nothing.
- [ ] **Step 1: Failing tests** (`toolblock_test.go`):
  - `TestToolBlockDone`: AgentTool `{ID: "t1", Tool: "read", Input: {"path":"a.go"}}`, AgentToolEnd `{ID: "t1", Text:
    "1 x"}` → view row `▸ Read a.go ✓`; with `Err` → `✗`.
  - `TestEditBlockOpenWithDiff`: AgentTool edit with Before `a\nb\n` After `a\nc\n` → rows contain `▾ Edit`,
    `- b` red, `+ c` green.
  - `TestCtrlO`: three closed read blocks → Ctrl+O opens the last; again opens all; again closes all.
  - `TestToolOutputCut`: 250-line output open → 200 lines and `… 50 more lines`.
  - `TestToolEndUnknownID`: end for `zz` → state unchanged.
  - cmd `TestBackendToolEvents`: a turn running edit → AgentTool with ID, Before/After, then AgentToolEnd with that ID.
- [ ] **Step 2:** `go test ./internal/tui/ ./cmd/clicoder/` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** PASS (existing transcript tests updated only where a tool row now ends in `✓`).
- [ ] **Step 5:** Commit `tui: tool blocks with results, diffs and Ctrl+O`.

### Task 5: the permission dialog

**Files:**
- Modify: `internal/tui/types_ai.go` (`Ask{ID, Tool, Arg, Command, Pattern string; Sel int; Reasoning bool; Draft
  Editor}`; `AgentEvent.Reply chan<- model.Approval`, `AgentEvent.Pattern`), `agentev.go` (`askKey`), `chat.go`
  (draw the dialog), `turn.go` (`answer(model.Approval)`), `types.go` (`Effect.Approval model.Approval` replacing
  `Allow`), `cmd/clicoder/tuibackend.go` (`Approve` sends `Pattern: agent.ShellPattern(cmd)` for shell and returns the
  UI's `Approval`)
- Create: `internal/tui/askview.go`, `internal/tui/askdialog_test.go`

**Interfaces:**
- Produces:
  - Options: `Allow once`, `Always allow edits this session` (edit/write) or `Always allow <Pattern> this session`
    (shell with a pattern; no option 2 otherwise), `Deny  (tab: add a reason)`.
  - Keys after `askGrace`: `1`/`2`/`3` answer at once; `↑↓` move `Sel`; Enter answers `Sel`; Esc denies; Tab on Deny
    enters reason mode (the draft input saved in `Ask.Draft`, the input box takes the reason; Enter denies with
    `Reason`; Esc returns to the options); Ctrl+C denies and cancels at any time; scroll keys scroll.
  - View: a box above the input box: `┌ <Tool> <Arg> ─…┐`, preview rows (Edit/Write: `diffRows` of the entry with
    `Ask.ID`; Bash: the command, control characters shown as `strconv.Quote` does, wrapped), at most
    `min(12, space-6)` preview rows then `… N more`, a blank row, the options with `▸` on `Sel`; selected option
    orange. The input box shows the reason in reason mode, else stays as it was (locked).
- [ ] **Step 1: Failing tests** (`askdialog_test.go`):
  - `TestAskDialogKeys`: `2` → Approval `{Allow, Always}`; `3` → `{}`; Down+Enter → `{Allow, Always}`; Esc → `{}`.
  - `TestAskDialogReason`: Down Down Tab, type `use vet`, Enter → `{Reason: "use vet"}`, input draft restored.
  - `TestAskDialogShellPattern`: shell ask with Pattern `npm test*` → view has `2 Always allow npm test* this
    session`; Pattern "" → no option 2 and key `2` does nothing.
  - `TestAskDialogDiffPreview`: ask for an edit entry with a diff → view shows its `+`/`-` rows inside the box.
  - `TestAskDialogEscapesCommand`: command `"echo a\x1b[2Jb"` → the view has `\x1b` written out, no ESC byte in
    the frame text.
  - `TestAskDialogGrace`: `1` within `askGrace` → no answer.
  - run test `TestRunAskApproval` (existing `TestRunAskReply` updated): `1` → backend gets `{Allow: true}`.
  - cmd `TestBackendAlwaysShell`: UI answers Always for `go test ./x` → a later `go test ./y` in the same session runs
    with no AgentAsk.
- [ ] **Step 2:** `go test ./internal/tui/ ./cmd/clicoder/` → FAIL.
- [ ] **Step 3:** Implement (the y/n row goes away).
- [ ] **Step 4:** PASS.
- [ ] **Step 5:** Commit `tui: permission dialog`.

### Task 6: docs, measure, full gate

- [ ] **Step 1:** README (tool blocks, Ctrl+O, dialog keys, `write`/`glob`), `/help` text (Ctrl+O), CLAUDE.md
  status, backlog (Next up: phase 4b; measurements).
- [ ] **Step 2:** Full gate (fmt, vet, test, lint ×3 OSes, archcheck) and WSL test binaries for `tui`, `cmd`,
  `agent`, `tool`, `ui` → pass.
- [ ] **Step 3:** Release build: idle RAM and `BenchmarkFirstFrame`; scripted conhost run (job's `drive.exe` on a
  clicoder pid started by this session, temp home): no key here, so check the welcome screen, `/help` shows Ctrl+O,
  and a clean exit; the dialog and blocks are covered by tests and need a real key by hand.
- [ ] **Step 4:** Commit `docs: phase 4a`.
