# Plan 6 — TUI phase 2: slash commands, palette, shortcuts, `@` files, custom commands

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** In `clicoder --tui`:
- typing `/` at the start of the input opens a command popup above the input box. It has two columns (name, gray description cut with `…`), the selected row on a light-orange background with black text, at most 10 rows with a scrollbar, and a fuzzy filter. ↑↓ select, Enter runs, Tab fills the name, Esc closes.
- built-in commands: `/help` `/agents` `/models` `/connect` `/new` `/sessions` `/compact` `/clear` `/editor` `/init` `/undo` `/exit`. The ones phase 2 can run do so; the rest say which phase brings them.
- custom commands come from `.md` files in `<project>/.clicoder/commands/` and `~/.clicoder/commands/`. The file name is the command, `description:` in the frontmatter is the description, the body is the prompt, and `$ARGUMENTS` is replaced.
- Ctrl+P opens the same list as a palette. Tab / Shift+Tab switch the agent Build ↔ Plan. Esc closes popups and dialogs. `@` opens a file popup that inserts `@path`.

**Architecture:** All in `internal/tui`, kept pure where possible:
- **Pure:**
  - fuzzy match;
  - the command list;
  - popup state in `Update`;
  - popup and dialog drawing;
  - command actions returning `Effect`s.
- **IO edges:**
  - reading command files;
  - listing project files for `@`;
  - running the external editor;
  - a console that can be suspended and resumed for `/editor`.
- `cmd` passes nothing new except the existing `Options`.

**Tech Stack:** Go 1.25 stdlib only. No new dependency.

**Spec:** `docs/superpowers/specs/2026-12-20-tui-design.md`. Binding sections:
- §5 palette;
- §6.3 keys;
- §8 (only the agent indicator and the Tab switch; Plan behavior comes in phase 3);
- §10 commands and popup;
- §11 `@` (popup only, no attachment) and custom commands;
- §13 item 2.

Custom commands are moved from phase 5 to phase 2 at the user's request (2026-12-20). `/sessions` in the popup stays a phase-5 notice.

## Global Constraints

- Everything in phase 1's Global Constraints still holds: stdlib only, type-file layout, size limits, pure core, palette values, startup < 20 ms, and no idle timers.
- Popup copy and colors, exact:
  - selected row background `#fab283` with black (`#000000`) text;
  - name column white;
  - description gray `#808080`;
  - cut long text with `…`;
  - scrollbar `┃` in gray on the popup's right edge, only when there are more than 10 items.
- Built-in commands and descriptions, exact (name → description):
  - `help` → `Show shortcuts and commands`;
  - `agents` → `Switch agent (Build / Plan)`;
  - `models` → `Choose a model`;
  - `connect` → `Add a provider API key`;
  - `new` → `Start a new session`;
  - `sessions` → `Open a previous session`;
  - `compact` → `Summarize the conversation now`;
  - `clear` → `Clear the screen (keeps the conversation)`;
  - `editor` → `Edit the input in $EDITOR`;
  - `init` → `Write AGENTS.md for this project`;
  - `undo` → `Undo the last turn`;
  - `exit` → `Quit clicoder`.
- Not yet runnable → notice, exact form: `/<name> is not available yet (phase N)`. The phases are:
  - `models`, `connect`, `compact`, `init` → 3;
  - `undo` → 4;
  - `sessions` → 5.
- Unknown `/word` sent with Enter → notice `unknown command /word`. The input is kept.
- Custom command names: `a-z 0-9 - _` only, so other files are skipped. Only the folder level is read, not subfolders. A project command overrides a global one with the same name. A built-in beats a custom command, and a one-time notice says `custom command /<name> is shadowed by the built-in`.
- Agent colors: Build blue `#5c9cf5`, Plan orange `#f5a742`, in the input box's agent row and its left border.
- `@` file list:
  - `git ls-files` (cwd = project) when it succeeds;
  - otherwise a walk that skips `.git`, `node_modules`, `.venv` and `.clicoder`;
  - at most 20 000 paths, with `/` separators;
  - listed once, on the first `@`.
- `/editor`:
  - the editor is `$VISUAL`, else `$EDITOR`, else `notepad` (Windows) or `vi` (other);
  - it runs on a temp file `clicoder-*.md` holding the input;
  - on exit the file's text (trailing newline trimmed) replaces the input;
  - an editor that fails to start leaves the input unchanged and shows the notice `editor: <error>`.

## Review Focus

1. **Only a leading `/` opens the command popup.** A `/` elsewhere, or a message like `/tmp/x is big`, sent while the popup is closed, is an ordinary message unless its first word is a known command. → `TestSlashOnlyAtStart`, `TestSlashPathIsMessage` (Task 3).
2. **Arguments.** `/name args…` with a space closes the popup. Enter then runs `name` with `args`. A custom command whose prompt uses `$ARGUMENTS`, picked from the popup with no args, fills `/name ` and waits for the arguments instead of running empty. → `TestSlashArgs`, `TestCustomNeedsArgs` (Task 5).
3. **`/editor` must not lose or steal keystrokes.** While the editor runs, our reader must not consume input. After it exits, raw mode, the alt screen and reading are back. → `TestRunEditorSuspends` (Task 7) with a fake console. On Windows, the reader waits on the input handle and a cancel event instead of blocking in `ReadConsoleInputW`. On Unix, the read is cancellable (Task 7).
4. **Small screens.** The popup gets at most the rows above the input box (welcome screen: above the box, the logo is hidden while the popup is open). At heights where 0 rows fit, it is not drawn and keys still work. → `TestPopupTinyHeight` (Task 4).
5. **Bad command files.** A missing folder, an unreadable file, a file without frontmatter, CRLF line endings, or an empty body all still load (description `""`, prompt = body) or are skipped, never failing the UI. → `TestLoadCommandsEdgeCases` (Task 2).

---

### Task 1: Fuzzy match and the built-in command list

**Files:**
- Create: `internal/tui/fuzzy.go`, `internal/tui/commands.go`
- Modify: `internal/tui/types.go` (Item), `internal/tui/enums.go` (ItemKind)
- Test: `internal/tui/fuzzy_test.go`, `internal/tui/commands_test.go`

**Interfaces:**
- Produces:
  - `type Item struct{ Name, Desc, Prompt string; Kind ItemKind; Phase int }`;
  - `ItemKind`: `ItemBuiltin`, `ItemCustom`, `ItemFile`, `ItemAgent`;
  - `fuzzyScore(query, s string) (int, bool)`;
  - `filterItems(items []Item, query string) []Item`;
  - `builtinCommands() []Item`.

- [ ] **Step 1: Write the failing tests**
  - `TestFuzzyScore`:
    - `("", "help")` matches;
    - `("hp", "help")` matches;
    - `("ph", "help")` does not match;
    - `("HE", "help")` matches (case ignored);
    - `score("he","help") > score("he","the-help")`, because the start of the string wins;
    - `score("cl","clear") > score("cl","compact-list")`, because adjacent characters win;
    - `score("ed","my-edit") > score("ed","mended")`, because the start of a word (after `-`, `_`, `/`, `.`, or space) wins.
  - `TestFilterItems`:
    - query `""` keeps the order given;
    - query `"c"` puts `clear`, `compact` and `connect` before items without `c`, which are dropped;
    - a tied score puts the shorter name first, then name order.
  - `TestBuiltinCommands`: the 12 names in the order of the Global Constraints, with the exact descriptions and the phases.
- [ ] **Step 2: Run, expect FAIL** (undefined). `go test ./internal/tui/ -run 'Fuzzy|FilterItems|Builtin'`
- [ ] **Step 3: Implement.**
  - `fuzzyScore`: a greedy in-order match, case-folded by rune. Points:
    - +1 per match;
    - +5 when a match is adjacent to the previous one;
    - +8 when it starts a word;
    - +10 when it is at index 0.
  - `filterItems`: a stable sort by score descending, then `len(Name)`, then `Name`.
- [ ] **Step 4: Run, expect PASS.**
- [ ] **Step 5: Commit** `feat(tui): fuzzy match and the built-in command list`

### Task 2: Custom commands from `.md` files

**Files:**
- Create: `internal/tui/customcmd.go`
- Test: `internal/tui/customcmd_test.go`

**Interfaces:**
- Consumes `Item`, `builtinCommands()`.
- Produces:
  - `parseCommand(name, md string) Item`: Kind `ItemCustom`, Desc from frontmatter, Prompt = body;
  - `loadCommands(project, home string) (items []Item, notices []string)`: both are folder roots (`<cwd>`, `<home>`); it reads `.clicoder/commands/*.md` under each;
  - `expandArgs(prompt, args string) string`;
  - `mergeCommands(builtin, custom []Item) ([]Item, []string)`: the builtins first, then customs sorted by name, plus the shadow notices.

- [ ] **Step 1: Write the failing tests**
  - `TestParseCommand`:
    - frontmatter `---\ndescription: Review the diff\n---\nReview $ARGUMENTS.` → Desc `Review the diff`, Prompt `Review $ARGUMENTS.`;
    - with no frontmatter → Desc `""`, Prompt = the whole text;
    - CRLF input gives the same result;
    - other frontmatter keys are ignored.
  - `TestExpandArgs`:
    - `("Review $ARGUMENTS.", "parser")` → `Review parser.`;
    - with no `$ARGUMENTS` in the prompt and non-empty args, the args are appended after a blank line;
    - with empty args, `$ARGUMENTS` becomes `""`.
  - `TestLoadCommands` (temp dirs):
    - project `review.md` and global `review.md` + `deploy.md` give project `review` and global `deploy`;
    - `Bad Name.md` and `notes.txt` are skipped;
    - a subfolder is ignored.
  - `TestLoadCommandsEdgeCases`:
    - missing folders give `nil, nil`;
    - an empty file loads with an empty prompt.
  - `TestMergeCommands`: a custom `help` is dropped with the notice `custom command /help is shadowed by the built-in`.
- [ ] **Step 2: Run, expect FAIL.**
- [ ] **Step 3: Implement.** Use `os.ReadDir` and `os.ReadFile`. Check names with a loop over runes, not regexp. Treat any read error on a single file as skip-that-file. Files are read once at start; there is no watching.
- [ ] **Step 4: Run, expect PASS.**
- [ ] **Step 5: Commit** `feat(tui): custom slash commands from .clicoder/commands`

### Task 3: Popup state and keys in `Update`

**Files:**
- Create: `internal/tui/popup.go`
- Modify: `internal/tui/app.go`, `internal/tui/types.go` (Popup, State fields, Effect fields), `internal/tui/enums.go` (PopKind)
- Test: `internal/tui/popup_test.go`

**Interfaces:**
- Consumes `filterItems`, `Item`.
- Produces:
  - `type Popup struct{ Kind PopKind; Items []Item; Sel, Top int; Query string }`;
  - `PopKind`: `PopNone`, `PopSlash`, `PopPalette`, `PopFiles`, `PopAgents`.
- New State fields:
  - `Commands []Item` (merged list);
  - `Files []string`;
  - `Pop Popup`;
  - `Notice string`;
  - `Help bool`.
- New Effect fields:
  - `Typed string` (the text for history when it differs from `Submit`);
  - `NeedFiles bool`;
  - `Editor bool`.
- `popupRows = 10`.

**Rules:**
1. After each editor change, `syncPopup` recomputes. The slash popup is open iff `Buf[0]=='/'`, the text has no space or newline, and no other popup is open. Its query is the text after `/`.
2. The `@` popup opens when the token at the cursor starts with `@`, where a token starts at the line start or after a space. On the first open it sets `Effect.NeedFiles` when `Files == nil`.
3. While a popup is open:
   - ↑/↓ move `Sel`, wrapping, and keep `Sel` inside `[Top, Top+popupRows)`;
   - Esc closes it (the slash popup stays closed until the input changes);
   - Tab fills: slash gives `"/"+name+" "`, files give `@path ` in place of the token;
   - Enter picks the item.
4. Ctrl+P opens the palette (`PopPalette`) over the whole command list. Runes, Backspace and the cursor keys edit `Pop.Query`, not the input.
5. Tab / Shift+Tab with no popup open toggle `State.Agent` between `Build` and `Plan`.
6. Any key clears `Notice`. With `Help` set, Esc or Enter clears it and other keys are ignored.

- [ ] **Step 1: Write the failing tests** (use the existing `st()`/`key`/`typeText` helpers):
  - `TestSlashOpensAndFilters`: `/cl` opens with `Items[0].Name=="clear"`.
  - `TestSlashOnlyAtStart`: ` /` and `a/` do not open.
  - `TestSlashPathIsMessage`: `/tmp/x is big` + Enter gives `Effect.Submit=="/tmp/x is big"`, because the first word `tmp/x` is not a command.
  - `TestPopupNavWraps`: ↑ from 0 goes to the last item, and `Top` follows.
  - `TestPopupEscKeepsInput`.
  - `TestPopupTabFills`: `/he` + Tab gives the input `/help `.
  - `TestPaletteCtrlP`: Ctrl+P, type `ex`, Enter gives `Effect.Quit`. The input is unchanged.
  - `TestTabSwitchesAgent`: Build → Plan → Build. Shift+Tab does the same.
  - `TestAtOpensFiles`: `see @in` gives `PopFiles`, with `NeedFiles` set once.
  - `TestAtTabInserts`: with Files `["internal/tui/app.go"]`, `see @app` + Tab gives `see @internal/tui/app.go `.
  - `TestNoticeClears`.
- [ ] **Step 2: Run, expect FAIL.**
- [ ] **Step 3: Implement.** `Update` routes to `popupKey` first when `Pop.Kind != PopNone` or `Help`. Enter on a picked command calls `runCommand` (Task 5). Until Task 5 lands, Task 3 calls a stub that returns `s, Effect{}` for everything but `exit`.
- [ ] **Step 4: Run, expect PASS.**
- [ ] **Step 5: Commit** `feat(tui): command, palette and file popups with keys`

### Task 4: Drawing popups, the help dialog, notices and the agent color

**Files:**
- Create: `internal/tui/popupview.go`, `internal/tui/helpview.go`
- Modify: `internal/tui/inputbox.go` (agent color), `internal/tui/welcome.go`, `internal/tui/chat.go`, `internal/tui/style.go` (`colSel = #fab283`, `colBlack`)
- Test: `internal/tui/popupview_test.go`

**Interfaces:** consumes `Popup` and `State`. Produces `drawPopup(f *Frame, p Popup, r rect, maxRows int)` and `drawHelp(f *Frame, s State)`.

**Layout:**
- The popup is drawn directly above the input box, the box's width, `min(len(Items), popupRows, space)` rows tall. It fills `colInput`.
- Name column: width = longest visible name + 2 (with `/` for commands, `@` for files), at most half the width.
- Description column: gray, `clip` with `…`.
- The selected row has `colSel` BG and black FG across the full width.
- The scrollbar `┃` sits in the last column, with its position proportional to `Top`.
- The palette (`PopPalette`) is a centered box (width `min(60, W-4)`). Its first row is `> query` and the list follows.
- Help is a centered box listing the §6.3 keys and the commands (built-in + custom), with `esc close` at the bottom.
- The notice is drawn gray on the row above the input box. On the welcome screen it takes the key-hint row.
- Agent row: `Build` blue or `Plan` orange, and the box's left border uses the same color.

- [ ] **Step 1: Write the failing tests:**
  - `TestPopupDraw`: an 80×24 chat with `/c` shows rows `/clear`, `/compact`, `/connect` above the box. The selected row's cells have BG `colSel`, and the description cells FG `colGray`.
  - `TestPopupScrollbar`: 12 items with `Top=2` give a `┃` in the last column.
  - `TestPopupTinyHeight`: H=5 with an open popup does not panic and draws 0 popup rows.
  - `TestHelpDraw`: contains `ctrl+p` and `/editor`.
  - `TestPlanAgentColor`: the agent row text `Plan` has FG `colOrange`.
  - `TestNoticeDrawn`.
- [ ] **Step 2: FAIL. Step 3: Implement. Step 4: PASS.**
- [ ] **Step 5: Commit** `feat(tui): draw popups, help, notices and the agent color`

### Task 5: Command actions

**Files:**
- Create: `internal/tui/actions.go`
- Modify: `internal/tui/popup.go` (replace the stub), `internal/tui/app.go` (Enter on `/name args`)
- Test: `internal/tui/actions_test.go`

**Interfaces:** `runCommand(s State, it Item, args string) (State, Effect)`.

**What each command does:**
- `help` sets `Help`.
- `agents` opens `PopAgents` with `Build` and `Plan`; Enter sets `Agent`.
- `clear` and `new` set `Msgs = nil`. Phase 2 has no session yet, so `new` also resets `Status`.
- `editor` sets `Effect.Editor`.
- `exit` sets `Effect.Quit`.
- Phases 3–5 commands set the notice `/<name> is not available yet (phase N)`.
- Custom commands:
  - give `Effect{Submit: expandArgs(prompt, args), Typed: original input}`;
  - append the expanded prompt to `Msgs`;
  - clear the input.
- When a custom command's prompt contains `$ARGUMENTS` and args are empty (picked from the popup), it fills the input with `"/"+name+" "` instead.
- Enter with the popup closed and input `/word rest`:
  - when `word` is a command, run it with `rest`;
  - when `word` contains no `/` and is not a command, show the notice `unknown command /word` and keep the input;
  - otherwise it is an ordinary message.

- [ ] **Step 1: Write the failing tests:**
  - `TestCommandHelp`, `TestCommandAgents`, `TestCommandClear`, `TestCommandExit`, `TestCommandEditorEffect`;
  - `TestCommandNotYet` (`/models` → `/models is not available yet (phase 3)`);
  - `TestUnknownCommand`;
  - `TestSlashArgs` (`/review parser` with a custom `review` → Submit `Review parser.`, Typed `/review parser`);
  - `TestCustomNeedsArgs`;
  - `TestCustomNoArgsRuns`.
- [ ] **Step 2: FAIL. Step 3: Implement. Step 4: PASS.**
- [ ] **Step 5: Commit** `feat(tui): slash command actions and custom command prompts`

### Task 6: Project files for `@` and command loading in the run loop

**Files:**
- Create: `internal/tui/files.go`
- Modify: `internal/tui/run.go` (load commands at start, after the first paint; `NeedFiles`; history uses `Typed`)
- Test: `internal/tui/files_test.go`, `internal/tui/run_test.go`

**Interfaces:** `listFiles(ctx context.Context, root string) []string`: `git ls-files -z --cached --others --exclude-standard`, with a fallback walk, capped at 20 000, sorted, `/`-separated. Errors give `nil`.

- [ ] **Step 1: Write the failing tests:**
  - `TestListFilesWalk`: in a temp dir (not git), with `a.go`, `sub/b.go`, `node_modules/x.js` and `.git/HEAD`, the result is `["a.go","sub/b.go"]`.
  - `TestListFilesCap`: a test seam `walkFiles(root, limit)` with limit 3 returns 3 paths.
  - `TestRunLoadsCommands`: home with `.clicoder/commands/hi.md`; typing `/hi` + Enter echoes the expanded prompt, and history saves `/hi`.
  - `TestRunNeedFiles`: typing `@` fills `Files` on the next state.
- [ ] **Step 2: FAIL. Step 3: Implement.**
  - `git ls-files` runs only when `<root>/.git` exists (no process for non-repos), via `exec.CommandContext` with a 2 s timeout.
  - The run loop applies `NeedFiles` synchronously; this is a one-time cost of ≤ the git call.
  - Commands load after the first paint, like history.
- [ ] **Step 4: PASS.**
- [ ] **Step 5: Commit** `feat(tui): @ file list and command loading`

### Task 7: `/editor` with a suspendable console

**Files:**
- Modify:
  - `internal/tui/ports.go` (console gets `Suspend() error` and `Resume() error`);
  - `internal/tui/run.go` (Effect.Editor);
  - `internal/tui/term_windows.go`, `internal/tui/types_windows.go`;
  - `internal/tui/term_unix.go`, `internal/tui/types_unix.go`;
  - `internal/tui/term_other.go`;
  - `internal/tui/run_test.go` (the fake gets Suspend/Resume).
- Create: `internal/tui/editor_ext.go` (`editorCmd(getenv func(string) string, goos string) []string`, `editText(ctx, argv []string, text string) (string, error)`)
- Test: `internal/tui/editor_ext_test.go`, `internal/tui/run_test.go`

**Rules:**
- Suspend:
  1. stop reading input: the reader goroutine must be parked, not blocked in a read that would take the editor's keys;
  2. write the leave sequences;
  3. restore the original modes.
- Resume:
  1. set raw mode again;
  2. write the enter sequences;
  3. restart reading;
  4. force a full repaint (`prev = nil`).
- Windows: `Read` waits with `WaitForMultipleObjects([inHandle, cancelEvent])` (kernel32, the same LazyDLL) before `ReadConsoleInputW`. `Suspend` signals the event; `Resume` resets it.
- Unix: the reader uses `syscall.SetNonblock(fd, true)` with `os.NewFile` so `SetReadDeadline(time.Now())` cancels a blocked read. `Suspend` sets the deadline and waits for the reader goroutine to stop. `Resume` clears it and restarts the goroutine.
- The test seam: `loop.edit func(ctx, text) (string, error)`, which defaults to `editText(ctx, editorCmd(...), text)`.

- [ ] **Step 1: Write the failing tests:**
  - `TestEditorCmd`:
    - `VISUAL="code -w"` gives `["code","-w"]`;
    - `EDITOR=vim` gives `["vim"]`;
    - with neither set, windows gives `["notepad"]` and linux `["vi"]`.
  - `TestEditTextRoundTrip`: a fake editor built with `go run`? No: use `os.Args[0]` as the editor with `-test.run=TestHelperEditor` and an env var, so the helper process rewrites the file. The text is `hi` and the result is `HI`.
  - `TestRunEditorSuspends`: the fake console records the call order Suspend → edit → Resume. The input becomes the edited text, and the output after Resume contains `\x1b[2J`.
  - `TestRunEditorError`: the edit returns an error, the input is unchanged, and `Notice` starts with `editor:`.
- [ ] **Step 2: FAIL. Step 3: Implement.** Cross-compile linux/darwin/freebsd/windows and run the Linux test binary in WSL, as in phase 1.
- [ ] **Step 4: PASS.**
- [ ] **Step 5: Commit** `feat(tui): /editor suspends the console and runs $EDITOR`

### Task 8: Docs, gate, manual check

**Files:**
- Modify:
  - `README.md` (`--tui` row: phase 2);
  - spec §13 (custom commands moved to phase 2, user request 2026-12-20);
  - `docs/superpowers/backlog.md` (measurements);
  - `internal/tui/view_test.go` (`BenchmarkFirstFrame` with 30 custom commands loaded stays < 2 ms).

- [ ] Run the full gate: `golangci-lint fmt ./... && go generate ./... && go vet ./... && go test ./... && golangci-lint run ./... && go run ./tools/archcheck ./...`. Also run `GOOS=linux golangci-lint run ./...`.
- [ ] Manual check (Windows Terminal + cmd.exe):
  - `/`, filter, ↑↓, Enter, Tab, Esc;
  - Ctrl+P;
  - Tab agent switch;
  - `@`;
  - `/help`, `/clear`, `/editor` (notepad), `/exit`;
  - a custom command with `$ARGUMENTS`.
- [ ] Measure the RAM again and write it into the backlog.
- [ ] Commit `docs: TUI phase 2 notes and measurements`.
