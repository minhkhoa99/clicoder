# Plan 7 — TUI phase 3a: the AI in the UI, streaming, Markdown, status, modes

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `clicoder` in a terminal talks to the model:
- Enter sends the input as a turn. The answer streams in and is rendered as Markdown with highlighted code.
- Each tool call shows as one line. The conversation scrolls.
- The status line shows session tokens, cost, context and cache use.
- Esc or Ctrl+C stops a turn.
- The permission mode (Shift+Tab) applies to the turn. A tool call that must ask shows a yes/no prompt.
- `/new`, `/compact` and `/init` work. `AGENTS.md` at the project root goes into the cached prompt.

**Architecture:**
- `tui` stays free of `agent`. It declares a `Backend` port that `cmd` implements over `agent.Agent`.
- One goroutine runs each turn and reports through `emit` into a channel the event loop owns.
- `OnAgent(state, event)` is pure, like `Update`.
- The transcript becomes `[]Entry`. `View` renders only the rows it shows.
- Markdown and highlighting are pure: text and width in, styled lines out.

**Tech Stack:** Go 1.25 stdlib only.

**Spec:**
- `docs/superpowers/specs/2026-12-20-tui-design.md`, binding sections:
  - §4.2 (one event goroutine, agent in its own goroutine, ≤ ~60 frames/s while streaming);
  - §5.2 (chat screen; tool blocks only as a one-line `▸ Name arg`);
  - §7 (Markdown and highlighting);
  - §8 (the mode line in the user message);
  - §10 (`/new`, `/compact`, `/init`);
  - §13 item 3 without its config/provider part;
  - §4.3 (`agent.Compact`; `harness` reads `AGENTS.md`).
- `docs/superpowers/specs/2026-12-20-tui-modes-layout-design.md` §2 (modes).

**Split of phase 3** *(Claude's call)*: phase 3 has two independent systems.
- This plan covers the AI in the UI.
- **Plan 8 (phase 3b)** covers `~/.clicoder/config.json`, extra providers in `llm.Router`, `/connect` and `/models` (spec §9.1). Until then `/connect` and `/models` keep their phase-3 notice.

**Interim decisions until phase 4** *(Claude's call)*:
- A tool call that must ask gets a one-line yes/no prompt, not the §9.2 box with diff and "always allow".
- Tools show as one line without ✓/✗ or output (`OnToolDone`, Ctrl+O and the mouse are phase 4).
- Scrolling is keyboard only.

## Global Constraints

- Everything in plans 5–6's Global Constraints still holds:
  - stdlib only;
  - `type` only in `types.go`/`enums.go`/`ports.go`/`errors.go`;
  - file ≤ 250 lines, func ≤ 50, params ≤ 4, nesting ≤ 3, line ≤ 120;
  - pure core;
  - startup < 20 ms to the first frame, no idle timers.
- `tui` imports no internal package but `model`.
- `cmd` wires `tui` to `agent`.
- Model-visible text is logged, append only. The mode line goes into the logged user message. History is never edited.
- The session is created lazily at the first turn, so opening the UI and quitting leaves no session file.
- The REPL (`--repl`) and `evolve`'s probe keep their behavior. Everything new in `cmd` is TUI-only, except `AGENTS.md` in the prefix (both).
- Colors are the existing palette:
  - `colGray #808080`, `colWhite #eeeeee`, `colBlue #5c9cf5`, `colOrange #f5a742`, `colPurple #9d7cd8`, `colGreen #7fd88f`, `colRed #e06c75`;
  - code block background `#141414`;
  - inline code background `#2a2a2a`.
- Copy, exact:
  - mode lines `[Plan mode: read-only. Explore and reply with a plan; do not edit files.]` and `[Build mode: you may edit files and run commands.]`;
  - ask prompt `Allow <Name> <arg>? y/n`;
  - status hint `esc interrupt`;
  - busy notice `wait for the answer, or esc to stop`;
  - scrolled indicator `↓ new`;
  - `/compact` result `conversation compacted`;
  - `/compact` on an empty session `nothing to compact`.

## Review Focus

1. **The model asks while the user is typing.** The prompt takes y/n/Enter/Esc, the half-typed input survives, and the input is locked until the answer. Test in Task 3.
2. **Ctrl+C or Esc during an ask.** It denies and stops the turn, and the agent goroutine is not left waiting on the reply. Test in Task 7.
3. **A burst of text deltas** (thousands per second). Paints are coalesced to ≥ 16 ms apart and the loop never blocks the agent forever. Test in Task 7.
4. **A long answer while scrolled up.** The view stays put and `↓ new` shows; Ctrl+End follows again. Test in Task 6.
5. **An unclosed code fence mid-stream.** Lines after it are still highlighted as that language, and the raw partial last line is not parsed. Test in Task 4.

---

### Task 1: agent — `Compact`, `ModeNote`, plan note for subagents

**Files:**
- Modify: `internal/agent/compact.go`, `internal/agent/task.go`, `internal/agent/policy.go`
- Test: `internal/agent/compact_test.go`, `internal/agent/policy_mode_test.go`, `internal/agent/task_test.go`

**Interfaces:**
- Produces:
  - `func (a *Agent) Compact(ctx context.Context) (TurnResult, error)`;
  - `func ModeNote(prev, cur model.PermMode, first bool) string`;
  - `var ErrNothingToCompact = errors.New("nothing to compact")` in `errors.go`.

- [ ] **Step 1: Write the failing tests**
  - `TestCompactNow`: an agent with 2 history messages and `Window` 0 (auto-compaction off). Call `Compact(ctx)`. Expect one provider call whose last message is `compactPrompt`, then `History` == 1 message starting with `summaryLead`, and `res.Usage` counting that call.
  - `TestCompactEmpty`: no history → `ErrNothingToCompact`.
  - `TestModeNote`, as a table:
    - `(Ask, Plan, false)` → plan line + `"\n"`;
    - `(Plan, Ask, false)` → build line + `"\n"`;
    - `(Ask, AutoEdit, false)` → `""`;
    - `(Plan, Plan, false)` → `""`;
    - `(_, Plan, true)` → plan line;
    - `(_, Ask, true)` → `""`.
  - `TestTaskInPlanGetsNote`: parent `Cfg.Mode = PermPlan`. The child's first user message starts with the plan line.
- [ ] **Step 2:** `go test ./internal/agent/` → FAIL (undefined).
- [ ] **Step 3: Implement**
  - Split `maybeCompact` into the threshold check and `compact(ctx, res *TurnResult) error`. `Compact` calls `compact` without the threshold, then flushes the log.
  - `ModeNote` returns the exact lines from Global Constraints. "Plan" means `cur == PermPlan`; the other modes look the same to the model.
  - In `Task.Run`, prefix the child's prompt with `ModeNote(0, child.Cfg.Mode, true)`.
- [ ] **Step 4:** `go test ./internal/agent/` → PASS. `golangci-lint run ./internal/agent/...` → 0 issues.
- [ ] **Step 5: Commit** `feat(agent): Compact on demand, ModeNote, plan mode reaches subagents`

### Task 2: harness — `AGENTS.md` in the prefix

**Files:**
- Modify: `internal/harness/load.go`
- Test: `internal/harness/load_test.go`

**Interfaces:**
- Produces: `Load(home, root)` appends the section `"# AGENTS.md\n\n" + <trimmed file>` to `Static` (after `tools.md`) when `<root>/AGENTS.md` exists and is not empty. `LoadUser` does not.

- [ ] **Step 1: Write the failing tests**
  - `TestLoadAgentsMD`: with `AGENTS.md` = `"build: go build\n"`, `Static` ends with `"# AGENTS.md\n\nbuild: go build"`, and `Prefix(nil).StaticCount` grows by 1.
  - `TestLoadAgentsMDKeepsHash`: `Hash` is equal with and without the file *(Claude's call: the hash names the harness files; `AGENTS.md` is project content)*.
  - `TestLoadUserNoAgentsMD`.
- [ ] **Step 2:** FAIL.
- [ ] **Step 3: Implement** in `Load` after `Assemble`: `os.ReadFile(filepath.Join(root, "AGENTS.md"))`. A missing file is no section. Any other read error is a warning in `h.Warnings`, not a failure. Append after `Hash` is computed.
- [ ] **Step 4:** `go test ./internal/harness/ ./cmd/...` → PASS. The REPL's cmd tests still pass; their temp roots have no `AGENTS.md`.
- [ ] **Step 5: Commit** `feat(harness): AGENTS.md at the project root joins the cached prefix`

### Task 3: tui — Backend port, transcript and agent events (pure)

**Files:**
- Modify: `internal/tui/types.go`, `internal/tui/enums.go`, `internal/tui/ports.go`, `internal/tui/app.go`, `internal/tui/actions.go`, `internal/tui/view.go`, every test that sets `s.Msgs`
- Create: `internal/tui/agentev.go`
- Test: `internal/tui/agentev_test.go`

**Interfaces:**
- Produces, in `ports.go`:
  ```go
  // Backend runs the AI for the UI; cmd implements it over agent.Agent. Calls come one at a time from a
  // goroutine of the run loop; progress goes to emit, which blocks only until the loop takes it or ctx ends.
  type Backend interface {
  	Turn(ctx context.Context, text string, mode model.PermMode, emit func(AgentEvent)) TurnEnd
  	Compact(ctx context.Context, emit func(AgentEvent)) TurnEnd
  	Reset() // /new: the next turn starts a new session
  }
  ```
- Produces, in `types.go`:
  - `AgentEvent{Kind AgentKind; Text, Tool string; Input json.RawMessage; End TurnEnd; Reply chan<- bool}`;
  - `TurnEnd{Status Status; Note string; Err bool}`. `Note` is a line to show, such as `[cancelled]`, `error: …`, `[stopped: max_tokens]`, `conversation compacted` or a warning; `Err` colors it red.
  - `Entry{Kind EntryKind; Text, Tool, Arg string; Mode model.PermMode}`;
  - `Ask{Tool, Arg string}`;
  - `State` fields:
    - `Log []Entry` replaces `Msgs`;
    - `Busy bool`;
    - `Ask *Ask`;
    - `Follow bool` and `Top int` (scroll, Task 6);
    - `NewBelow bool`.
  - `Effect` fields:
    - `Turn string`: text for the model. `Submit` stays the history entry;
    - `Cancel`, `Reply`, `Compact`, `Reset bool`;
    - `Allow bool`: the reply's value.
- Produces, in `enums.go`:
  - `AgentKind`: `AgentText`, `AgentTool`, `AgentAsk`, `AgentWarn`, `AgentEnd`;
  - `EntryKind`: `EntryUser`, `EntryAI`, `EntryTool`, `EntryNote`, `EntryErr`.
- Produces, in `agentev.go`:
  - `func OnAgent(s State, ev AgentEvent, now time.Time) State`;
  - `func toolLine(name string, input json.RawMessage) (tool, arg string)`.

**Behavior** (welcome until `len(s.Log) > 0`, chat after):
- **Submitting, no Backend** (`Options.Backend == nil`): Enter appends `EntryUser` and echoes as today (`Effect{Submit}`).
- **Submitting, with a Backend:**
  - Enter appends `EntryUser{Text, Mode: s.Mode}`, sets `Busy`, and returns `Effect{Submit: text, Turn: text}`.
  - A custom command sets `Turn` to its expanded prompt and `Submit` to what was typed; the entry shows the prompt, as today.
  - `/init` shows `/init` and sends `initPrompt`, exact: `Read this project (build and test commands, layout, conventions) and write AGENTS.md at its root: short, factual, for coding agents. Overwrite it if it exists.`
  - `/new` → `Effect{Reset}`, `Log` nil, `Status{}`.
  - `/compact` → `Busy`, `Effect{Compact}`.
  - The phase-3 notices for `new`, `compact` and `init` go away. `models` and `connect` keep theirs.
- **Busy:**
  - Enter sets the notice `wait for the answer, or esc to stop`.
  - Esc (no popup open) → `Effect{Cancel}`.
  - Ctrl+C: clears a non-empty input first; on an empty input → `Effect{Cancel}`, with no exit arming.
  - `/new` sets the same busy notice.
- **`OnAgent`:**
  - `AgentText` appends to the last entry if it is `EntryAI`, else starts one. If `!Follow`, it sets `NewBelow`.
  - `AgentTool` appends `EntryTool` from `toolLine`.
  - `AgentAsk` sets `Ask` from `toolLine`.
  - `AgentWarn` sets the notice.
  - `AgentEnd`:
    - clears `Busy` and `Ask`;
    - sets `Status`;
    - appends `EntryNote` (or `EntryErr` when `Err`) when `Note != ""`.
- **While `Ask != nil`:**
  - `y` or Enter → `Effect{Reply, Allow: true}`, `Ask` nil.
  - `n` or Esc → `Effect{Reply}`, `Ask` nil.
  - Ctrl+C → `Effect{Reply, Cancel}`, `Ask` nil.
  - Other keys do nothing; the input is kept.
- **`toolLine`:**
  - display names: `read→Read`, `edit→Edit`, `shell→Bash`, `grep→Grep`, `glob→Glob`, `skill→Skill`, `task→Task`; others → title case;
  - `task › x` maps both sides;
  - arg = the first of the JSON string fields `path`, `pattern`, `command`, `name`, `prompt`;
  - newlines → spaces.

- [ ] **Step 1: Write the failing tests** in `agentev_test.go`:
  - `TestSubmitStartsTurn`
  - `TestSubmitWhileBusy`
  - `TestEscCancels`
  - `TestCtrlCBusy`: text first, then cancel
  - `TestOnAgentStreams`: 3 `AgentText` events make one AI entry; a tool between makes 2 AI entries
  - `TestAskKeys`: table over y / Enter / n / Esc / Ctrl+C / `x`; input `"draft"` survives
  - `TestTurnEndNote`
  - `TestToolLine`: table: `{"shell", {"command":"go test\n./..."}}` → `Bash`, `go test ./...`; `task › read` → `Task › Read`
  - `TestCommandsNowRun`: `/init` / `/new` / `/compact` effects; `/models` keeps its notice
- [ ] **Step 2:** FAIL.
- [ ] **Step 3: Implement.**
  - Rename `Msgs` → `Log` everywhere, test helpers too: `chatWith` sets `Log: []Entry{{Kind: EntryUser, Text: "hi"}}`.
  - `st()` and `start` set `Follow: true`.
  - `Options.Backend Backend`, copied to `State.HasAI bool` so `Update` knows which submit applies.
- [ ] **Step 4:** `go test ./internal/tui/` → PASS.
- [ ] **Step 5: Commit** `feat(tui): Backend port, transcript entries and agent events`

### Task 4: tui — Markdown to styled lines (pure)

**Files:**
- Create: `internal/tui/markdown.go`, `internal/tui/mdinline.go`
- Modify: `internal/tui/types.go` (`span`, `mdLine`)
- Test: `internal/tui/markdown_test.go`

**Interfaces:**
- Consumes: `highlightLines` (Task 5). Until Task 5 lands, code lines are one plain span; Task 5's test pins the colors.
- Produces:
  - `type span struct{ Text string; St Style }`;
  - `type mdLine []span`;
  - `func renderMarkdown(src string, w int, partial bool) []mdLine`. `partial`: the text after the last `\n` is still streaming and is shown raw, as one plain `colWhite` span.

**Rules (spec §7):**
- `#`–`###` headings are bold; `#` uses `colWhite`, the others too; the marks are dropped.
- Inline marks:
  - `**bold**`, `*italic*`/`_italic_`;
  - `` `code` `` on `#2a2a2a`;
  - `[text](url)`: text underlined, then ` url` in gray. No OSC 8 *(Claude's call: not every terminal supports it, and the URL stays visible)*.
- Fenced ```` ```lang ````:
  - a gray `lang` label row;
  - code rows on `#141414` padded to `w`, never wrapped (cut with `…`);
  - an unclosed fence stays code to the end.
- Lists:
  - `-`/`*` → `• `; `1.` kept;
  - 2 columns of indent per nesting level, from the source's leading spaces / 2;
  - wrapped lines hang under the text.
- Quotes: `> ` → gray `│ ` + italic text.
- `---`/`***` → a gray `─` row of width `w`.
- Tables (`|` rows with a `---` separator row):
  - columns padded to their widest cell;
  - when the total is over `w`, the widest column shrinks first and its cells are cut with `…`;
  - the separator is drawn as `─`.
- Paragraph text wraps at word boundaries to `w` with styles kept, using the same display-width functions as `wrap.go`.

- [ ] **Step 1: Write the failing tests:**
  - `TestMDHeading`
  - `TestMDInline`: spans and styles for `"a **b** *c* `d` [e](u)"`
  - `TestMDFence`: label row, background, no wrap
  - `TestMDUnclosedFence`: `partial=true` with a fence opened 2 lines up; the complete lines are code-styled, the raw tail is one span
  - `TestMDList`: nesting and hanging indent at `w=20`
  - `TestMDQuote`
  - `TestMDRule`
  - `TestMDTable`: alignment; shrink at `w=20` with `…`
  - `TestMDWrapVietnamese`: `"Tiếng Việt có dấu"` wraps by display width, no split inside a cluster
- [ ] **Step 2:** FAIL.
- [ ] **Step 3: Implement.** Line-based: classify each complete line (fence, heading, list, quote, rule, table row, text), then join paragraph text and wrap.
- [ ] **Step 4:** PASS; lint 0 issues.
- [ ] **Step 5: Commit** `feat(tui): Markdown rendering to styled lines`

### Task 5: tui — syntax highlighting (pure)

**Files:**
- Create: `internal/tui/highlight.go`, `internal/tui/langs.go`
- Modify: `internal/tui/types.go` (`langSpec`)
- Test: `internal/tui/highlight_test.go`

**Interfaces:**
- Produces:
  - `type langSpec struct{ Keywords, Types []string; Line []string; Block [2]string; Quotes string }`;
  - `var langs map[string]*langSpec`, with aliases:
    - `go`;
    - `js javascript ts typescript jsx tsx`;
    - `py python`;
    - `rs rust`;
    - `java`, `cs csharp`, `c h cpp c++ hpp`;
    - `json`, `yaml yml`;
    - `sh bash zsh shell`, `ps1 powershell pwsh`;
    - `sql`, `html xml`, `css`, `diff patch`;
  - `func highlightLines(lang string, lines []string) [][]span`.
- Colors:
  - keyword `colPurple`;
  - type `colBlue`;
  - string `colGreen`;
  - comment `colGray` italic;
  - number `colOrange`;
  - other `colWhite`.
  - `diff`: `+` lines green, `-` red, `@@` blue.
  - `html`: tag names keyword-colored.
  - An unknown language is all `colWhite`.

- [ ] **Step 1: Write the failing tests:**
  - `TestHighlightGo`: `func f() string { return "x" } // c` → keyword / type / string / comment colors at the right runes
  - `TestHighlightBlockCommentSpansLines`: `/* a` + `b */ x`
  - `TestHighlightDiff`
  - `TestHighlightUnknown`
  - `TestHighlightAliases`: every alias resolves
  - `TestMDFenceHighlighted`: Task 4's fence uses these colors
- [ ] **Step 2:** FAIL.
- [ ] **Step 3: Implement.**
  - One generic scanner driven by `langSpec`. A block comment state carries across lines.
  - Keywords are matched on whole identifiers. Numbers start with a digit.
  - Keyword tables are the builder's call (spec §12), at least the language's reserved words.
- [ ] **Step 4:** PASS.
- [ ] **Step 5: Commit** `feat(tui): syntax highlighting for fenced code`

### Task 6: tui — chat view: entries, scrolling, status, ask row

**Files:**
- Modify: `internal/tui/chat.go`, `internal/tui/app.go` (scroll keys)
- Create: `internal/tui/transcript.go`
- Test: `internal/tui/transcript_test.go`

**Interfaces:**
- Consumes: `renderMarkdown`, `Entry`, `State.Follow/Top/NewBelow/Ask/Busy`.
- Produces:
  - `func transcriptRows(s State, w int) []mdLine`: all rows, oldest first;
  - `drawMessages` shows rows `[Top, Top+areaH)`, or the last `areaH` when `Follow`.

**Rows:**
- `EntryUser`:
  - a `┃` bar in `barColor(e.Mode)` at column 1;
  - text from column 3, word-wrapped to `w-4`.
- `EntryAI`: `renderMarkdown(text, w-4, partial)` at column 3. `partial` holds for the last entry while `Busy`.
- `EntryTool`: gray `▸ <Tool> <arg>` at column 3, cut with `…`.
- `EntryNote`: gray at column 3. `EntryErr`: `colRed` at column 3.
- One blank row between entries.

**Scrolling:**
- `Follow` starts true (set in `start`).
- PgUp:
  - `Top = (Follow ? total-areaH : Top) - (areaH-2)`, at least 0;
  - `Follow = false`.
- PgDn: `Top += areaH-2`. Reaching the bottom sets `Follow = true` and clears `NewBelow`.
- Ctrl+Home: `Top = 0`, `Follow = false`.
- Ctrl+End: `Follow = true`.
- While `!Follow && NewBelow`: a gray `↓ new` right-aligned on the row above the input box.

**Status line:**
- `statusText` as today.
- Right side: `esc interrupt` while `Busy`, the quit hint as today otherwise.

**Ask row:** while `Ask != nil`, the row above the input box shows `Allow <Tool> <arg>? y/n` in `colOrange`, cut with `…`.

- [ ] **Step 1: Write the failing tests:**
  - `TestTranscriptKinds`: one entry of each kind; check columns and colors
  - `TestTranscriptFollow`: 100 AI lines, the last line visible
  - `TestScrollKeys`: PgUp/PgDn/Ctrl+Home/Ctrl+End move `Top`/`Follow` as above
  - `TestScrolledStaysPut`: `Follow=false`, `OnAgent` adds 10 lines, the visible rows are unchanged and `↓ new` is shown
  - `TestStatusBusyHint`
  - `TestAskRow`
  - `TestCtrlHomeDecoded`: `"\x1b[1;5H"` → `KeyHome` + `ModCtrl`; add it to the decoder if missing
- [ ] **Step 2:** FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4:** PASS; snapshot tests of the welcome screen unchanged.
- [ ] **Step 5: Commit** `feat(tui): chat transcript with Markdown, scrolling, status and ask row`

### Task 7: tui — run loop drives the Backend

**Files:**
- Modify: `internal/tui/run.go`, `internal/tui/types.go` (`loop` fields)
- Create: `internal/tui/turn.go`
- Test: `internal/tui/turn_test.go`

**Interfaces:**
- Consumes: `Backend`, `OnAgent`, `Effect{Turn, Cancel, Reply, Allow, Compact, Reset}`.
- Produces: `loop` fields:
  - `backend Backend`;
  - `agent chan AgentEvent` (buffer 64);
  - `cancel context.CancelFunc`;
  - `reply chan<- bool`.

**Behavior:**
- `Effect.Turn`/`Compact`:
  - `tctx, cancel := context.WithCancel(ctx)`;
  - a goroutine calls the Backend with `emit` = send on `l.agent`, or drop when `tctx` is done;
  - when the Backend returns, it sends `AgentEvent{Kind: AgentEnd, End: end}`.
- The events loop gets a case for `l.agent`:
  - it keeps `ev.Reply` in `l.reply`, then `s = OnAgent(s, ev, now)`;
  - `AgentText` schedules a paint ≥ 16 ms after the last one (one timer, like the resize settle); other kinds paint at once.
- `Effect.Reply` sends `Allow` on `l.reply`, without blocking: the channel has buffer 1 from `cmd`. Then `l.reply = nil`.
- `Effect.Cancel` calls `l.cancel`.
- `Effect.Reset` calls `backend.Reset()`.
- Quitting while busy cancels the turn and waits for its `AgentEnd`, at most 2 s.

- [ ] **Step 1: Write the failing tests.** `fakeBackend` sends scripted events.
  - `TestRunTurnStreams`: text, tool, end; the output has the answer and the status
  - `TestRunAskReply`: the backend asks, gets `true` after `y`
  - `TestRunCancelDuringAsk`: Ctrl+C → the backend's ctx is done, the reply is false or ctx ends, and `AgentEnd` arrives
  - `TestRunCoalescesText`: 2000 one-rune events → fewer than 200 paints, measured by counting the painter's cursor-home sequence in the fake output
  - `TestRunQuitWhileBusy`
- [ ] **Step 2:** FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4:** `go test -race ./internal/tui/` → PASS.
- [ ] **Step 5: Commit** `feat(tui): run turns on the Backend from the event loop`

### Task 8: cmd — the Backend over `agent.Agent`

**Files:**
- Create: `cmd/clicoder/tuibackend.go`
- Modify:
  - `cmd/clicoder/types.go`: `tuiBackend`, `wiring`;
  - `cmd/clicoder/run.go`: `build` takes `wiring{Out io.Writer; Approver agent.Approver; Sink agent.Sink}` instead of `*ui.Prompter`;
  - `cmd/clicoder/hooks.go`: warnings to a func;
  - `cmd/clicoder/tui.go`: `runTUI(ctx, cfg, p agent.Provider)`, `Options.Backend`;
  - `cmd/clicoder/main.go`.
- Test: `cmd/clicoder/tuibackend_test.go`

**Interfaces:**
- Consumes: `tui.Backend`, `tui.AgentEvent`, `tui.TurnEnd`, `tui.Status`, `agent.ModeNote`, `agent.(*Agent).Compact`, `build`, `openSession`, `tool.GitState`.
- Produces: `tuiBackend{cfg config.Config; p agent.Provider; a *agent.Agent; w *session.Writer; last model.PermMode; turns int; total model.Usage; cost float64}`, implementing `tui.Backend`.

**Behavior:**
- **First `Turn`** (or `Compact`) after start or `Reset`:
  - build the agent with `wiring`:
    - `Out`: a writer that emits each line as `AgentWarn`;
    - `Approver`: emits `AgentAsk` with a buffered `Reply`, then waits for it or `ctx.Done()` (→ false);
    - `Sink`: `OnText` → `AgentText`, `OnTool` → `AgentTool`;
  - log the git state as `replState.logGit` does, once per new session.
  - The emit funcs of the current call are swapped in per call; the agent is built once per session.
- **`Turn`:**
  - set `a.Cfg.Mode = mode`;
  - send `agent.ModeNote(b.last, mode, b.turns == 0) + text`;
  - `b.last, b.turns = mode, b.turns+1`;
  - after the turn, add `res.Usage` + `res.SubUsage` to `total`, and `budget.Cost(res.Usage, budget.Prices[model]) + res.SubCost` to `cost`.
- **`Status`:**
  - `Tokens` = `total.Input + CacheRead + CacheWrite + Output`;
  - `HasCost` = the model is in `budget.Prices`;
  - `Ctx` = `a.Used / a.Cfg.Window` (0 when no window);
  - `Cache` = `budget.CacheRatio(total)`.
- **`Note`:** the text `report` prints today. Move its switch into `endNote(res, err) (string, bool)` and use it in both `report` and here. A non-empty `res.Warn` is appended as `"warning: " + Warn`.
- **`Compact`:** `ErrNothingToCompact` → Note `nothing to compact`. Success → `conversation compacted`.
- **`Reset`:** closes the writer; `a = nil`, `turns = 0`, `total = {}`, `cost = 0`.
- **On quit:** `runTUI` closes the writer after `tui.Run` returns.

- [ ] **Step 1: Write the failing tests** with `fakeProvider`:
  - `TestBackendTurn`: the answer streams as `AgentText`; `End.Status.Tokens == 12`; one session file
  - `TestBackendNoSessionUntilTurn`: building the backend makes no file
  - `TestBackendPlanNote`: second turn in plan → the logged user message starts with the plan line; a third in ask → the build line
  - `TestBackendAsk`: a shell call in `PermAsk` emits `AgentAsk`; replying false → the tool result `denied by user`
  - `TestBackendReset`: the next turn makes a second session file
  - `TestBackendCompact`
  - `TestReplStillPrints`: the REPL's output is unchanged after the `build` refactor (existing `TestRunOneTurnAndResume` covers it; keep it green)
- [ ] **Step 2:** FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4:** `go test ./cmd/... ./internal/...` → PASS; `go run ./tools/archcheck ./...` → clean.
- [ ] **Step 5: Commit** `feat: the TUI talks to the agent`

### Task 9: docs, measurements, manual check list

**Files:**
- Modify: `README.md`, `CLAUDE.md`, `docs/superpowers/backlog.md`, `internal/config/load.go` (`--tui` help: drop "no AI")

- [ ] **Step 1:** Measure on Windows with the release build (`-trimpath -ldflags "-s -w"`) and record in the backlog's phase-3 measurements:
  - startup to the first frame (`BenchmarkFirstFrame*`);
  - idle RAM (working set / private) in conhost.
  - Targets: < 20 ms, < 30 MB.
- [ ] **Step 2:** README: the `clicoder` row says the UI talks to the AI, plus the keys Esc / PgUp / PgDn / Ctrl+Home / Ctrl+End and `AGENTS.md`. CLAUDE.md status: phase 3a built, plan 8 next.
- [ ] **Step 3:** Backlog "Next up":
  - the manual check: a real turn, streaming, a fenced block, Shift+Tab plan then an edit request (refused), an ask (y/n), Esc mid-answer, `/compact`, `/new`, `/init`, a long answer scrolled;
  - then plan 8.
- [ ] **Step 4:** Full gate:
  - `golangci-lint fmt ./... && go vet ./... && go test ./... && golangci-lint run ./... && go run ./tools/archcheck ./...`;
  - `GOOS=linux` and `GOOS=darwin` lint;
  - the Linux tests in WSL.
- [ ] **Step 5: Commit** `docs: TUI phase 3a`
