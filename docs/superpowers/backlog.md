# Backlog

Work outside Plans 1–4, which are all merged (2026-12-20). Ordered by priority.
Tick the box and note the commit when an item is done.

## Verify what exists

- [ ] **Real-model run.** `evolve`, hooks and subagents are only tested against fake
  providers. Do one run on a small git repo: a task, then `clicoder evolve`, then
  `--rollback`. Check the reflect prompt quality and the probe token cost.
- [ ] **Re-measure targets.** Startup < 20 ms and idle RAM < 30 MB (CLAUDE.md). Plans 2–4 added
  code and nobody re-measured. The first task now runs `git` (a few tens of ms), but startup should not.

## Project hygiene

- [ ] **README.** It has only build/run. Add:
  - harness layers;
  - `hooks.json` and `--trust-hooks`;
  - profiles and the task tool;
  - `clicoder evolve`, with `--rollback` and its limits;
  - the `--yes` and `--quiet` flags.
- [ ] **CI** (GitHub Actions, no `.github/` yet): `go vet`, `go test`, `golangci-lint`,
  `go run ./tools/archcheck ./...` on push and PR, on Windows and Linux.
- [ ] **Release builds:** `CGO_ENABLED=0` static binaries for windows/linux/darwin × amd64/arm64,
  built on tag.
- [ ] **LICENSE:** the repo is public without one.
- [x] **Commit author email.** History rewritten to the GitHub noreply address and force-pushed
  (2026-12-20). This repo's `user.email` is set to that noreply address too.

## Features

- [ ] **More providers** (OpenAI, DeepSeek, Gemini…) behind `agent.Provider`, one file each in
  `internal/llm` (spec §12b).
- [ ] **Subcommands** `clicoder resume` (pick a past session) and `clicoder fork` (spec §14).
- [ ] **Exact JSON format of each session event**, documented (spec §14).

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
