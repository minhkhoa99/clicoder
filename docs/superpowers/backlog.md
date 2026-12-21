# Backlog

Work outside Plans 1–4, which are all merged (2026-12-20). Ordered by priority.
Tick the box and note the commit when an item is done.

## Next up (handoff, 2026-12-20)

TUI phase 3a (plan 7: the AI in the UI) is merged into `main` (2026-12-20). Phase 3b (plan 8: `config.json`,
more providers, `/connect`, `/models`) is merged too.

1. Try it by hand with a real key (`ANTHROPIC_API_KEY`), in Windows Terminal and conhost: a real turn and its
   streaming; an answer with a fenced code block (colors) and a table; Shift+Tab to `plan`, then ask for an edit
   (it must be refused); in `ask`, a shell command and an edit (the dialog: its diff, all three answers, a deny
   reason, "always" then a second matching call that runs without asking; Ctrl+O on the blocks); Esc in the middle of an
   answer; `/compact`, `/new`, `/init` (writes `AGENTS.md`); a long answer scrolled with PgUp/PgDn/Ctrl+Home/Ctrl+End
   and `↓ new` while scrolled up. A scripted conhost run on 2026-12-20 without a key checked the error path, the
   lazy session file, `/compact` and `/new`, and a clean exit.
2. With a real provider: `/connect` to OpenRouter (or a local Ollama) lists its models; a turn on
   `ollama/<model>` (no key) and on `openrouter/<model>`; `/models` mid-conversation starts a new session.
3. Phase 4a (plan 9: tool blocks, diffs, the permission dialog, `write`/`glob`) and phase 4b (plan 10: `@`
   attachments, `!` shell, mouse) and phase 4c (plan 11: `/undo`) are built. Next: phase 5 (`/sessions`, spec §10).
4. By hand: the mouse wheel and a click on a tool block in Windows Terminal, conhost and a Unix terminal (scripted
   runs cannot send mouse input); Shift+drag still selects; `"mouse": false` gives plain drag back. In conhost the
   UI now turns QuickEdit off while the mouse is on: check clicks arrive and Shift+drag still selects.
5. With a real key: `/undo` after a turn that edited files (they come back, the message is back in the input), twice,
   after a turn that ran a shell command (the warning), and after editing a file by hand (the "changed since" list).

## Verify what exists

- [ ] **Real-model run.** `evolve`, hooks and subagents are only tested against fake
  providers. Do one run on a small git repo: a task, then `clicoder evolve`, then
  `--rollback`. Check the reflect prompt quality and the probe token cost.
- [x] **Re-measure targets.** Startup < 20 ms and idle RAM < 30 MB (CLAUDE.md). Plans 2–4 added
  code and nobody re-measured. The first task now runs `git` (a few tens of ms), but startup should not.
  Measured 2026-12-20 on Windows 11, release build (10.7 MB): `--help` 12 ms, launch to EOF exit
  (harness load + session open) 14 ms, median of 10 incl. process spawn; idle at the prompt
  9 MB working set, 13 MB private.

- [x] **TUI phase 1 measured** (2026-12-20, Windows 11, release build 10.7 MB, `clicoder --tui`):
  idle 9.0 MB working set / 13.3 MB private, 12.6 MB after typing; first frame (View + full Paint at
  200×50) 0.53 ms. Typing, send, ↑ history and Ctrl+C twice checked in a new console window (scripted keys);
  conhost (`cmd.exe`) and real IME input still to be tried by hand.

- [x] **TUI phase 4c measured** (2026-12-21, Windows 11, release build 11.2 MB): idle 9.9 MB working set /
  13.5 MB private at 100×30; first frame 0.21 ms (`BenchmarkFirstFrame`). A scripted conhost run (temp home, no key)
  checked `/undo` before any turn (`nothing to undo`) and a clean exit. Undo of real turns is covered by tests (fake
  provider, real files) until a run with a key (Next up 5).

- [x] **TUI phase 4b measured** (2026-12-21, Windows 11, release build 11.2 MB): idle 9.5 MB working set /
  13.5 MB private at 100×30; first frame 0.21 ms (`BenchmarkFirstFrame`). A scripted conhost run (temp home, no
  key) ran `!echo hi` and `!git --version` (Bash blocks with ✓), `/help` listing `!` and the mouse, and a clean exit.
  Mouse input is covered by decode tests only (Next up 4).

- [x] **TUI phase 4a measured** (2026-12-21, Windows 11, release build 10.7 MB): idle 9.9 MB working set /
  13.7 MB private at 100×30; first frame 0.20 ms (`BenchmarkFirstFrame`). A scripted conhost run (temp home, no
  key) checked the welcome screen, `/help` listing Ctrl+O, and a clean exit. Tool blocks, diffs and the permission
  dialog are covered by tests only until a run with a real key (Next up 1).

- [x] **TUI phase 3b measured** (2026-12-20, Windows 11, release build 11.1 MB): idle 9.7 MB working set /
  13.7 MB private at 100×30; first frame 0.19 ms (`BenchmarkFirstFrame`). A scripted conhost run with a temp home
  checked `/models` (list, gray `(no key: …)` row and its `setx` hint, filter, switch in place, `config.json` model
  and recent written, `"mouse"` kept) and `/connect` to an unreachable URL (fetch error, typed model, saved provider,
  key hint), then a clean exit. No real provider run (no key on this machine).

- [x] **TUI phase 2 measured** (2026-12-20, Windows 11, release build 10.4 MB): idle 9.2 MB working set /
  14.0 MB private. First frame at 200×50 with 30 custom commands and the `/` popup open 0.21 ms
  (`BenchmarkFirstFrameCommands`; < 2 ms target). RAM with the popup and a 20 000-file `@` list not measured
  (scripted keys could not focus the console window); expect ~+2 MB for 20 000 paths.
  `/editor` on Unix checked in a real pty (WSL, python `pty` driver, fake editor): keys reach the editor,
  the input comes back, clean exit.

- [x] **TUI phase 3a measured** (2026-12-20, Windows 11, release build 10.5 MB): idle 9.9 MB working set /
  13.8 MB private in conhost at 100×30. First frame at 200×50 0.24 ms (`BenchmarkFirstFrame`), 0.26 ms with 30
  custom commands. Not measured: RAM after a long transcript (no key here); the transcript is re-rendered each
  paint, at most every 16 ms while streaming.

## TUI phase 4c: review minors deferred (2026-12-21)

All fixed before the merge.

- [x] A failed `edit` of a missing path logs `existed: false`; `/undo` then warns "changed since" for a file that
  never existed. Skip the check when it is still absent.
- [x] `!` output sent with the undone turn is lost (`b.ran` was cleared); `!` blocks run after the turn are cut from
  the transcript but still go with the next message.
- [x] The transcript cut and the text put back can disagree: an unlogged failed attempt is the last user entry;
  `/init` and custom commands put back the expanded prompt.
- [x] The undo confirm panel ignores Ctrl+C and overflows with many warnings (its key line drawn off the panel).
- [x] Folders a turn created stay after their files are removed.
- [x] A missing subagent log blocks every undo with a raw read error; warn "not kept" instead.
- [x] `Restore` trusts the logged path; check it is inside the root before phase 5 reopens logs from disk.
- [x] The shell warning also fires for denied or never-run shell calls.
- [x] Older: `logged()` is false after a mid-turn compaction, so `b.ran` is sent again and `b.turns`/`b.last` lag.

## TUI phase 4b: review minors deferred (2026-12-21)

All fixed on `plan-11-tui-4c` (2026-12-21), except the last: `!` is the user's own command, so it
stays outside pre-tool hooks and the mode; only the deny list applies (decided, spec §10 names only deny).

- [x] Data race: `winConsole.Size` writes `left`/`top`, called from the loop (after Resume) and the reader. Set the
  origin only in `Read`.
- [x] Each mouse move on Windows wakes the loop with an empty read: View and Diff run, nothing is written. Skip empty
  reads in `events`.
- [x] `ev.Key >= KeyWheelUp` routes any key appended later to `mouseKey`; list the three keys.
- [x] The wheel and clicks act on the transcript behind `/help`, `/models`, popups and the ask dialog.
- [x] `@` gives no notice for a path it skips (typo, outside, link, a path with spaces that `Fields` splits).
- [x] `@a.go @./a.go` attaches the file twice (dedupe by resolved path).
- [x] The `path="…"` attribute and the attached text are not escaped (a file may hold `</file>`).
- [x] The `@` popup inside `!` inserts `@path`; in PowerShell `@name` is splatting. Insert the bare path there.
- [x] Unix terminals without SGR (1006) mouse send X10 reports, which decode as typed runes.
- [x] `!` skips pre-tool hooks (only the deny list applies) and runs in `plan` mode; the spec names only deny.

## TUI phase 4a: review minors deferred (2026-12-21)

Both fixed on `plan-11-tui-4c` (2026-12-21): the ask carries its own preview; the row cache is also
bounded by the bytes its keys hold (16 MiB).

- [x] The dialog's diff comes from `OnTool`, before pre-tool hooks run: a hook that rewrites an edit's input
  makes the dialog show the old change. Fix: preview after the hooks (pass the final input with the ask).
- [x] Row-cache keys hold `Out` + `Diff` (up to ~160 KB each); every open/done change makes a new key, so up to
  1024 stale keys can pin memory. Fix: cache by entry index + a version, or an LRU.

## TUI phase 3b: review minors deferred (2026-12-20)

All fixed before the merge. A built-in name still keeps its key env var when config.json leaves `keyEnv` out
(the spec); its config `baseURL` now beats the `*_BASE_URL` env var.

- [x] Ctrl+P during `/connect` opens the palette; its Enter drives the hidden dialog, its Esc closes the dialog, and at
  the model step it replaces the fetched list. Ignore Ctrl+P while the dialog is open.
- [x] The key-env check (`^[A-Z_][A-Z0-9_]*$`) accepts a key made only of capitals and digits (e.g. `AKIA…`); also
  refuse very long names, or ones unset in the environment that look random.
- [x] Esc in `/connect` does not cancel the running `GET /models` (it ends within 10 s and its answer is ignored).
- [x] A config provider named like a built-in cannot be keyless (`cmp.Or` keeps the built-in key env), and
  `OPENAI_BASE_URL` etc. still beat its `baseURL`; `/connect`'s list may then come from another server than turns use.
- [x] `pickModel` changes the UI before `Providers.Use` can fail; restore model and provider on an error other than
  "not saved" (unreachable today: Busy covers the turn lock).
- [x] A failed `/connect` save clears the chosen model and the fetched list; keep them until the save succeeds.
- [x] The model step accepts ids with spaces or control characters.
- [x] `ErrUnknownProvider` names `/connect`, which the REPL and `evolve` lack.
- [x] The atomic write replaces a symlinked `config.json` with a plain file; resolve the link first.

## TUI phase 3a: review minors deferred (2026-12-20)

All fixed in 5255120 (before the merge).

- [x] `runTUI` closes the session writer after `finish()` waits only 2 s; a turn stuck past that can race the close.
- [x] `tuiBackend.close` keeps `closeErr`, so each `/new` after a failed close doubles the saved error.
- [x] `ModeNote` state advances before the user message is logged; a turn cancelled during auto-compaction loses it.
- [x] The ask row locks scrolling (PgUp/PgDn ignored while an ask waits).
- [x] `NewBelow` survives a submit; PgUp on a transcript shorter than the screen unpins following.
- [x] Markdown: `link()` pairs any `[` with a later `](`; `**` inside `*italic*` closes it; no `__bold__`; table
  cells are not inline-styled; tables need leading pipes; `indexRunes` is O(rest) per mark.
- [x] Highlighting: an apostrophe opens a string in HTML and YAML.

## TUI phase 2: review minors deferred (2026-12-20)

Found by the final review of `plan-6-tui-2` (critical/important ones fixed in `8bd37a9`). All fixed on `plan-6-tui-2`
(2026-12-20): `be1a38d`, `1ae5778`, `199cad6`, `b90f12e`.

- [x] Ctrl+C under the palette, agents popup or Help clears the hidden input and leaves the overlay open; it does not clear `Notice`.
- [x] Enter on `/builtin args` drops the args (worst for not-yet commands); `slashCommand` turns the first newline in args into a space.
- [x] `@` completion with the cursor inside a token leaves the token's tail; paste is ignored in the palette and agents popups.
- [x] Welcome block jumps 2 rows when the logo hides for a popup; the scrollbar thumb on the selected row has the dark box BG.
- [x] Help/palette too small to draw still take keys and leave the input cursor visible; no test for keys with a 0-row popup.
- [x] Command files: empty frontmatter `---\n---\n` and `--- ` delimiters not recognised; no test for an unreadable `.md`.
- [x] `@` list: git only when `<root>/.git` exists (a repo subfolder walks); `gitFiles` buffers all output before the cap.
- [x] `/editor`: Unix Suspend does not join `readChunks` (a chunk read at suspend can be dropped); a Suspend failing after its
  point of no return never resumes; a console resized during the editor repaints at the old size until the next key (Windows).
- [x] `/editor`: an interrupt typed in the editor (emacs -nw `C-g`) quit clicoder after the editor exited; macOS cannot
  poll `/dev/tty` (kqueue); the Windows real-console reader had no automated test.
- [ ] **macOS `/editor` unverified.** Keys are now read from the tty's own path (`F_GETPATH`); nobody has run it on a Mac.
  If kqueue still refuses the device, `/editor` shows `editor: <error>` and the UI goes on.

## TUI phase 1: review minors deferred (2026-12-20)

Found by the final review of `plan-5-tui-1`; all fixed on `plan-5-tui-1` (2026-12-20).

- [x] Terminal not restored on SIGTERM/SIGHUP/Ctrl+Break (`signal.NotifyContext` in `mainTUI`).
- [x] Windows surrogate pair split across 128-record reads; any surrogate accepted as high (carry state in `winConsole`).
- [x] `ESC [` / `ESC O` leftovers never time out and swallow the next key (arm the timer for any ESC-led rest).
- [x] Windows `wRepeatCount` ignored; Alt+numpad characters (on the Alt key-up record) dropped.
- [x] Alt+Backspace, Alt+Left/Right and `ESC b`/`ESC f` are not word keys (macOS/Linux habit).
- [x] Up/Down keeps a rune offset, not a display column; edits to a recalled history entry are lost on the next Up/Down.
- [x] Echoed message collapses indentation (`strings.Fields` in `wrapWords`); sent text is intact.
- [x] Long cwd/status text is overwritten by the right-aligned version/quit hint (clip against it, shorten cwd from the left).
- [x] `to256` picks the wrong gray-ramp entry (0x808080 → 243, 0xeeeeee → 254).
- [x] `Frame.put` can leave an orphan continuation; a leading zero-width rune is 1 column in `clusterWidth`, 0 in `strWidth`.
- [x] History: trim races a second instance (fixed `.tmp` name); no byte cap per entry; whole file read at start.
- [x] `--tui` silently ignores `resume`/`fork`/`--resume`/`--trust-hooks`; a relative `--root` is used as-is for the history key.

## Project hygiene

- [x] **README.** It has only build/run. Add: (done 2026-12-20, plus providers and resume/fork)
  - harness layers;
  - `hooks.json` and `--trust-hooks`;
  - profiles and the task tool;
  - `clicoder evolve`, with `--rollback` and its limits;
  - the `--yes` and `--quiet` flags.
- [x] **CI** (GitHub Actions, no `.github/` yet): `go vet`, `go test`, `golangci-lint`,
  `go run ./tools/archcheck ./...` on push and PR, on Windows and Linux. `.github/workflows/ci.yml`;
  the Linux test run was checked locally under WSL (one Windows-only path case now skips elsewhere).
- [x] **Release builds:** `CGO_ENABLED=0` static binaries for windows/linux/darwin × amd64/arm64,
  built on tag. `.github/workflows/release.yml`: on `v*` tags, binaries + `SHA256SUMS` on a GitHub release.
- [x] **LICENSE:** the repo is public without one. MIT (2026-12-20).
- [x] **Commit author email.** History rewritten to the GitHub noreply address and force-pushed
  (2026-12-20). This repo's `user.email` is set to that noreply address too.

## Features

- [x] **More providers** (OpenAI, DeepSeek, Gemini…) behind `agent.Provider`, one file each in
  `internal/llm` (spec §12b). One OpenAI-compatible client (`openai.go`, `openai_stream.go`, stdlib)
  covers all three; `llm.Router` picks it for `openai/…`, `deepseek/…`, `gemini/…` model ids.
  Not sent to them yet: effort, max_tokens, task budget, thinking replay (DeepSeek reasoner); no
  prices or context windows in `budget` for their models.
- [x] **Subcommands** `clicoder resume` (pick a past session) and `clicoder fork` (spec §14).
  `clicoder resume|fork [id] [flags]`; no id lists the newest 20 top-level sessions. A fork is a
  byte copy of the log under a new id.
- [x] **Exact JSON format of each session event**, documented (spec §14). `docs/session-log.md`.

## Known limits of `clicoder evolve`

These are deliberate. Change them only with a design note.

- **Probes run in a clean `git worktree`.** Gitignored files (`node_modules`, `.venv`, `.env`,
  build outputs) are missing, so projects whose tests need them never get a winning candidate.
  Possible fix: an opt-in setup command (e.g. `npm ci`) per project, off by default. Never link
  the user's own directories, because probes must not write there.
- **Untracked files are not in the replay patch.** Only tracked changes are (`git diff HEAD`).
- **A session can be replayed only if:**
  - it started at the repository root (a subdirectory logs a note and no code state);
  - its first turn finished (`done`);
  - its uncommitted diff is ≤ 1 MiB.
- **Candidates replace whole files** and may edit only `system.md`, `tools.md` and `skills/<name>.md`.
  They never edit `guardrails.md`.
- **Probes never ask.** Shell commands outside `allow`, plus the `test` patterns from the
  user's own layers, are denied.
