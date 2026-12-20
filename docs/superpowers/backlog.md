# Backlog

Work outside Plans 1–4, which are all merged (2026-12-20). Ordered by priority.
Tick the box and note the commit when an item is done.

## Next up (handoff, 2026-12-20)

Where to pick up on another machine:

1. `git pull` on `main`, then `go build ./... && go test ./...` (Go 1.25 toolchain; `golangci-lint`, `stringer`).
2. Execute `docs/superpowers/plans/2026-12-20-plan-6-tui-phase-2.md` (TUI phase 2) on a new branch
   (`plan-6-tui-2`), task by task with TDD. It is approved in outline, not started:
   - slash popup (two columns, `#fab283` selection, 10 rows + scrollbar, fuzzy filter);
   - the 12 built-ins (phase-3+ ones answer `/<name> is not available yet (phase N)`);
   - custom `.md` commands with `$ARGUMENTS` (moved up from phase 5 at the user's request);
   - Ctrl+P palette, Tab Build/Plan, `@` file popup, `/help`, `/clear`, `/new`, `/editor`, `/exit`.
3. Stop after phase 2 so the user can try it in Windows Terminal and cmd.exe, as for phase 1.
4. Then phases 3–5 (spec §13): AI + streaming + Markdown; tools + permissions + diff; sessions.

Try the current state: `go install -trimpath -ldflags "-s -w" ./cmd/clicoder`, then `clicoder --tui`.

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
