# Backlog

Work outside Plans 1–4, which are all merged (2026-12-20). Ordered by priority.
Tick the box and note the commit when an item is done.

## Next up (handoff, 2026-12-20)

TUI phase 2 (plan 6) is built on branch `plan-6-tui-2`, not merged yet.

1. Try it by hand in Windows Terminal and cmd.exe (conhost): `go install -trimpath -ldflags "-s -w" ./cmd/clicoder`
   (GOBIN must be on PATH: `go env -w GOBIN=%USERPROFILE%\go\bin` here), then `clicoder`. Check: `/`, filter, ↑↓,
   Enter, Tab, Esc; Ctrl+P; Shift+Tab modes (and `clicoder --yes` reaching bypass); `@`; `/help`, `/clear`,
   `/editor`, `/exit`; a custom command with `$ARGUMENTS`; resizing the window (welcome layout, 6 sizes have
   snapshots in `internal/tui/testdata/`). A scripted conhost run on 2026-12-20 passed all of these but the colors.
   `/editor` on Windows is only unit-tested with a fake console: the real console suspend needs this check.
   Windows 11's new Notepad may return at once (its `notepad.exe` can hand off to the Store app); if so the input
   comes back unchanged, and `$EDITOR` (e.g. `code -w`) is the way.
2. Then merge `plan-6-tui-2` and write plan 7, phase 3 (spec §13): AI + streaming + Markdown. Phase 3 sets
   `agent.Config.Mode` from the UI's mode for each turn (`agent.Decide` already applies it, tested).
3. Phases 4–5 after that: tools + permissions + diff; sessions.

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

- [x] **TUI phase 2 measured** (2026-12-20, Windows 11, release build 10.4 MB): idle 9.2 MB working set /
  14.0 MB private. First frame at 200×50 with 30 custom commands and the `/` popup open 0.21 ms
  (`BenchmarkFirstFrameCommands`; < 2 ms target). RAM with the popup and a 20 000-file `@` list not measured
  (scripted keys could not focus the console window); expect ~+2 MB for 20 000 paths.
  `/editor` on Unix checked in a real pty (WSL, python `pty` driver, fake editor): keys reach the editor,
  the input comes back, clean exit.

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
