# TUI phase 3b: config.json, providers, /connect, /models — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Read and write `~/.clicoder/config.json`, route model ids to providers it adds (OpenAI-compatible, key in an
env var or none), and let the TUI add a provider (`/connect`) and switch model (`/models`).

**Architecture:** `config` owns the file (read, and a read-modify-write `Save` that keeps unknown keys). `llm.Router`
takes the file's providers as `Extra` endpoints next to the built-ins, and `llm.Choices` lists the models the UI can
offer. `tui` gets one new port, `Providers` (fetch a model list, save a provider, use a model), implemented by
`cmd`'s `tuiBackend`; the dialog and the list are pure state in `tui`, their IO runs in the run loop like turns do.

**Tech Stack:** Go 1.25, stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-20-tui-design.md` §9.1 (and §4.3, §10).

## Global Constraints

- Keys are never written to any file. `keyEnv` is the name of an env var; empty means no key (Ollama).
- Model id `<provider>/<model>`; built-ins `anthropic` (ids without a prefix), `openai`, `deepseek`, `gemini` always
  exist; a config provider with a built-in's name overrides its `baseURL`.
- Model order at start: `--model` > `CLICODER_MODEL` > `config.json` > `harness.json`. A model from `config.json` is
  not "explicit": `resume` keeps the session's model without an error.
- `/models`: fuzzy-filtered list, recent first, then each provider's models; a model whose key env var is empty is
  dimmed with `(no key: NAME)`. Picking another model when the session has a conversation starts a new session
  (`/new` + model); an empty session switches in place.
- `/connect`: 4 steps — name, base URL, key env var (prefilled `<NAME>_API_KEY`), model. The model step tries
  `GET {baseURL}/models`; on error the user types the id. Then save. If the env var is unset, show
  `setx NAME "<key>"` (Windows) or `export NAME=<key>` (Unix) and say to reopen the terminal.
- Project rules: types only in `types.go`/`enums.go`/`ports.go`/`errors.go` (split `types_x.go` over 250 lines);
  file ≤ 250 lines, func ≤ 50, params ≤ 4, nesting ≤ 3, line ≤ 120, gocognit ≤ 15; `tui` must not import `agent`
  or `llm`; `llm` and `config` must not import each other.

## Calls made in this plan (the spec is silent)

- Picking a model in `/models` also writes it as `config.json` `"model"` (the next start uses it) and pushes it to
  `"recent"` (most recent first, no duplicates, at most 10).
- Anthropic models are never dimmed: the SDK also takes a key from `ant auth login`, which clicoder cannot see.
  Built-in Anthropic list: `claude-fable-5-2`, `claude-opus-5-5`, `claude-sonnet-5-5`, `claude-haiku-5-5`.
  Built-in OpenAI-compatible providers list no models until `config.json` gives them some.
- After `/connect` the model is added to that provider's `models`; the UI does not switch to it (the note says to use
  `/models`).
- A malformed `config.json` stops the start with `config: ~/.clicoder/config.json: <err>` (exit 2): silently
  ignoring it would drop the user's providers.
- `"mouse"` is phase 4; it is kept on write (unknown keys survive) but not read yet.

## Review Focus

- A key pasted into the key-env step (e.g. `sk-…`, or any value that is not an UPPER_SNAKE env var name) is refused,
  so it never reaches `config.json` — Task 5 test `TestConnectRefusesKeyAsEnvName`.
- `/connect` inputs never enter the ↑ history (a URL with a token in it must not be recalled or saved to the history
  file) — Task 5 test `TestConnectNotInHistory`.
- `Save` keeps keys it does not know (`"mouse"`, future ones) and fields of other providers — Task 1 test
  `TestSaveKeepsUnknownKeys`.
- Switching model or saving a provider while a turn runs must neither freeze the UI nor race the router's map:
  the UI refuses while busy, and the backend refuses (TryLock) — Task 4 `TestModelsBusy`, Task 6
  `TestUseWhileTurnRuns`.
- A slow or dead `GET /models` must not hang the dialog: 10 s timeout, Esc cancels, a late answer after Esc is
  ignored — Task 6 `TestFetchLateAfterCancel`.

---

### Task 1: `config.json` read and save

**Files:**
- Modify: `internal/config/types.go`, `internal/config/load.go`, `internal/config/errors.go`
- Create: `internal/config/file.go`, `internal/config/file_test.go`

**Interfaces:**
- Produces:
  - `type File struct { Model string \`json:"model,omitempty"\`; Providers map[string]Provider \`json:"providers,omitempty"\`; Recent []string \`json:"recent,omitempty"\` }`
  - `type Provider struct { BaseURL string \`json:"baseURL"\`; KeyEnv string \`json:"keyEnv,omitempty"\`; Models []string \`json:"models,omitempty"\` }`
  - `Config.File File` (filled by `Load`); `Config.Model = cmp.Or(flag/env, File.Model)` with `Explicit["model"]` unchanged.
  - `func FilePath(home string) string` → `filepath.Join(home, ".clicoder", "config.json")`
  - `func ReadFile(home string) (File, error)` — missing file or `home == ""` → zero `File`, nil.
  - `func Save(home string, change func(*File)) error` — reads the raw object (`map[string]json.RawMessage`), decodes
    `File`, calls `change`, writes back only `model`, `providers`, `recent` (deleting a key whose value became empty),
    keeps all other keys, indents 2 spaces, writes atomically (temp file in the same dir + `os.Rename`), creates the
    dir (0o700) and the file (0o600).
  - `func PushRecent(recent []string, id string) []string` — `id` first, duplicates removed, at most 10.

- [ ] **Step 1: Failing tests** in `file_test.go`:
  - `TestReadFileMissing`: `ReadFile(t.TempDir())` → zero File, nil.
  - `TestReadFileBad`: file `{` → error wrapping the path (`strings.Contains(err.Error(), "config.json")`).
  - `TestSaveKeepsUnknownKeys`: file `{"mouse":false,"x":{"a":1},"providers":{"a":{"baseURL":"u"}}}`;
    `Save(home, func(f){ f.Providers["b"] = Provider{BaseURL:"v", KeyEnv:"B_KEY"}; f.Model = "b/m" })`;
    raw re-read has `"mouse":false`, `"x":{"a":1}`, providers `a` and `b`, model `b/m`.
  - `TestSaveCreates`: home without `.clicoder` → file created, `ReadFile` round-trips; on Unix mode is 0600.
  - `TestPushRecent`: `PushRecent([a b c], "b")` = `[b a c]`; 12 distinct pushes keep 10, newest first.
  - `TestLoadModelOrder` (in `load_test.go`): with `t.Setenv("HOME"/"USERPROFILE", dir)` and config model `c/m`:
    no flag → `c/m`, `Explicit["model"]` false; `CLICODER_MODEL=e/m` → `e/m`; `--model f/m` → `f/m`.
- [ ] **Step 2:** `go test ./internal/config/` → FAIL (undefined: ReadFile …).
- [ ] **Step 3:** Implement as in Interfaces. `Load` reads the file after the home is known; a read error returns
  `fmt.Errorf("config: %s: %w", path, err)`.
- [ ] **Step 4:** `go test ./internal/config/` → PASS.
- [ ] **Step 5:** Commit `config: read and save ~/.clicoder/config.json`.

### Task 2: llm — config providers, keyless endpoints, model list

**Files:**
- Modify: `internal/llm/types.go` (rename `endpoint` → exported `Endpoint`, add `Models []string`; `Router.Extra`),
  `internal/llm/router.go`, `internal/llm/openai.go`, `internal/model/types.go`
- Create: `internal/llm/catalog.go`, `internal/llm/catalog_test.go`

**Interfaces:**
- Produces:
  - `model.ModelChoice{ ID, Provider, NoKey string }` — `NoKey` is the empty env var's name, "" when usable.
  - `Router.Extra map[string]Endpoint` — config providers by name.
  - `func (r *Router) endpoint(name string) (Endpoint, bool)` — built-in, with `Extra[name]` over it: URL replaced;
    `KeyEnv`/`Models` replaced when the extra sets them. An extra-only name is its own endpoint.
  - `Stream`: when `KeyEnv == ""` no key is needed and no `Authorization` header is sent (`OpenAI.Key == ""`).
  - `func (o OpenAI) Models(ctx context.Context) ([]string, error)` — `GET {BaseURL}/models`, `Authorization` only
    when `Key != ""`, decodes `{"data":[{"id":…}]}`, returns ids sorted; non-200 → error with status and ≤ 4 KiB body.
  - `func Choices(extra map[string]Endpoint, getenv func(string) string) []model.ModelChoice` — the Anthropic list
    (see the plan's calls) with Provider `Anthropic`, then every endpoint by name (built-ins merged with extra,
    sorted), each model as `name/model`, Provider `ProviderName(id)`, NoKey per the env.
  - `ErrUnknownProvider` text becomes `unknown provider; add it with /connect or in ~/.clicoder/config.json`.

- [ ] **Step 1: Failing tests** (`catalog_test.go`, `httptest.Server`):
  - `TestRouterExtraProvider`: `Extra{"ollama": {URL: srv.URL}}`, model `ollama/qwen3:8b` streams from the server,
    request has no `Authorization` header and model `qwen3:8b`.
  - `TestRouterExtraOverridesURL`: `Extra{"openai": {URL: srv.URL}}`, env `OPENAI_API_KEY=k` → request hits `srv`
    with `Bearer k`.
  - `TestRouterExtraNeedsKey`: `Extra{"or": {URL: u, KeyEnv: "OR_KEY"}}`, env empty → `errors.Is(err, ErrNoKey)`.
  - `TestModels`: server returns `{"data":[{"id":"b"},{"id":"a"}]}` → `[a b]`; 401 → error containing `401`.
  - `TestChoices`: extra `{"ollama": {URL: u, Models: ["q"]}, "or": {URL: u, KeyEnv: "OR_KEY", Models: ["m"]}}`,
    env empty → contains `{claude-opus-5-5, Anthropic, ""}`, `{ollama/q, ollama, ""}`, `{or/m, or, "OR_KEY"}`; with
    `OR_KEY=x` the last has NoKey "".
- [ ] **Step 2:** `go test ./internal/llm/` → FAIL.
- [ ] **Step 3:** Implement as in Interfaces; existing router tests keep passing.
- [ ] **Step 4:** `go test ./internal/llm/` → PASS.
- [ ] **Step 5:** Commit `llm: config providers, keyless endpoints, model list`.

### Task 3: cmd wiring — router from config, options for the UI

**Files:**
- Modify: `cmd/clicoder/main.go`, `cmd/clicoder/tui.go`, `internal/tui/types.go` (Options, State)
- Create: `cmd/clicoder/providers.go`, `cmd/clicoder/providers_test.go`

**Interfaces:**
- Consumes: `config.File`, `llm.Endpoint`, `llm.Choices`.
- Produces:
  - `func endpoints(ps map[string]config.Provider) map[string]llm.Endpoint` (cmd, plain field copy).
  - `func newRouter(cfg config.Config) *llm.Router` — `llm.NewRouter(os.Getenv)` with `Extra = endpoints(...)`;
    used by the REPL, evolve and the TUI call sites.
  - `tui.Options.Models []model.ModelChoice`, `tui.Options.Recent []string`; `State.Models`, `State.Recent` copied
    from them at start.
  - `tuiBackend.extra map[string]llm.Endpoint` — the same map as the router's `Extra` (Task 6 adds to it).
- [ ] **Step 1: Failing test** `TestTUIOptionsModels`: config with provider `ollama` (models `[q]`) and recent
  `[ollama/q]` → `tuiOptions` gives `Recent [ollama/q]` and Models containing `ollama/q`; and
  `TestNewRouterUsesConfig`: `newRouter(cfg).Extra["ollama"].URL` is the config's.
- [ ] **Step 2:** `go test ./cmd/clicoder/` → FAIL.
- [ ] **Step 3:** Implement; `tuiOptions` takes the router's `Extra` for `llm.Choices`.
- [ ] **Step 4:** `go test ./cmd/clicoder/ ./internal/tui/` → PASS.
- [ ] **Step 5:** Commit `cmd: providers from config.json for the REPL and the UI`.

### Task 4: tui `/models`

**Files:**
- Modify: `internal/tui/enums.go` (`PopModels`, `ItemModel`, `ItemNoKey`), `types.go` (`Effect.Use string`),
  `actions.go` (`case "models"`), `popup.go` (`paletteKey` keeps `p.Kind` and takes the full list; `choose` for
  `PopModels`), `popupview.go` (palette layout for `PopModels`; `ItemNoKey` rows gray), `commands.go` (drop `Phase: 3`
  from `models`)
- Create: `internal/tui/models.go`, `internal/tui/models_test.go`

**Interfaces:**
- Produces:
  - `func modelItems(s State) []Item` — recent ids first (in order), then `s.Models` order, no duplicates; the current
    `s.Model` is included even when unknown; `Desc` = provider, or `(no key: NAME)` with `Kind ItemNoKey`.
  - `func pickModel(s State, it Item) (State, Effect)` — same model: nothing. `ItemNoKey`: notice
    `set NAME first (` + `keyHint(NAME)` + `)`. Else `s.Model`, `s.Provider` set, `s.Recent = pushRecent`; with a
    non-empty `s.Log` also `s.Log, s.Status = nil, Status{}` and notice `new session with <id>`; effect
    `Effect{Use: id}`.
  - `func keyHint(name string) string` — `setx NAME "<key>"` when `runtime.GOOS == "windows"`, else
    `export NAME=<key>`.
  - `/models` while `s.Busy` → `busyNotice`, no popup.
- [ ] **Step 1: Failing tests** in `models_test.go`:
  - `TestModelItemsOrder`: Models `[a, p/x, p/y]`, Recent `[p/y]`, Model `a` → names `[p/y a p/x]`.
  - `TestModelItemsCurrentUnknown`: Model `zz` not in Models → first item `zz`.
  - `TestModelsNoKeyDim`: a choice with NoKey `OR_KEY` → item Kind `ItemNoKey`, Desc `(no key: OR_KEY)`; picking it
    leaves Model unchanged, notice contains `OR_KEY`.
  - `TestModelsSwitchInPlace`: empty Log, pick `p/x` → Model `p/x`, Provider `p`, effect `Use: "p/x"`, Recent starts
    with `p/x`.
  - `TestModelsSwitchNewSession`: Log non-empty → Log nil, notice `new session with p/x`, effect `Use`.
  - `TestModelsFilter`: open `/models`, type `px` → only `p/x` left (fuzzy).
  - `TestModelsBusy`: Busy → `/models` gives `busyNotice`, `Pop.Kind == PopNone`.
- [ ] **Step 2:** `go test ./internal/tui/ -run Models` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `go test ./internal/tui/` → PASS (existing palette tests unchanged).
- [ ] **Step 5:** Commit `tui: /models picks the model`.

### Task 5: tui `/connect` dialog (pure)

**Files:**
- Modify: `internal/tui/types.go` (`State.Connect *Connect`; `Connect{Step int; Name, URL, KeyEnv, Model string;
  Fetching bool}`; `Effect.Fetch *Connect`, `Effect.Save *Connect`; `AgentEvent.List []string`), `enums.go`
  (`AgentModels`, `AgentSaved`), `app.go` (Enter and Esc route to the dialog first), `chat.go` (the prompt row
  where the ask row goes), `agentev.go` (`OnAgent` handles the two kinds), `commands.go` (drop `Phase: 3`)
- Create: `internal/tui/connect.go`, `internal/tui/connect_test.go`

**Interfaces:**
- Produces:
  - `func connectKey(s State, ev Event) (State, Effect, bool)` — handles Enter (submit the step) and Esc (cancel:
    `Connect = nil`, input cleared). Other keys edit the input as usual (and Up/Down move a model popup).
  - Steps and checks (a failed check leaves the step and sets a notice):
    1. name: trimmed, lowercased, `^[a-z0-9][a-z0-9._-]*$` — else `name: letters, digits, . _ - only`.
    2. base URL: `url.Parse`, scheme `http`/`https`, host non-empty, trailing `/` trimmed — else
       `base URL must start with http:// or https://`.
    3. key env var: input prefilled `strings.ToUpper(name)` with `.`/`-` → `_`, + `_API_KEY`; empty allowed; else
       `^[A-Z_][A-Z0-9_]*$` — else `enter the NAME of an environment variable, not the key itself`. On success
       `Fetching = true`, effect `Fetch: &copy`.
    4. model: Enter takes the selected `PopPick`-style popup item when the list popup is open, else the typed text
       (non-empty); effect `Save: &Connect{…}` with `Model` set.
  - Inputs are set with `setInput(s.Input, "")`, never `Sent()`: nothing enters the history.
  - The prompt row: `Connect a provider (N/4): <what> · Esc cancels`, `<what>` = `name, e.g. openrouter` /
    `base URL, e.g. https://openrouter.ai/api/v1` / `env var holding the key (empty: none)` /
    `model` (+ ` — loading list…` while Fetching).
  - `OnAgent(AgentModels)`: ignored unless `Connect != nil && Fetching`; `Fetching = false`; with `List` opens a
    palette-style popup (`PopModels` layout, items `ItemModel`, filtered by the input text); with `Text` (error)
    notice `could not list models (<err>); type the model id`.
  - `OnAgent(AgentSaved)`: `Text` set → error entry; else `Connect = nil`, `s.Models = ev.Models` (add
    `Models []model.ModelChoice` to `AgentEvent`), note entry `Connected <name>. /models to use <name>/<model>.` and,
    when the saved model's choice has NoKey, a second line `Set the key, then reopen the terminal: ` + `keyHint`.
- [ ] **Step 1: Failing tests** in `connect_test.go` (drive with `enter(s, text)`, `press(s, KeyEsc, 0)`):
  - `TestConnectFlow`: `/connect`, `openrouter`, `https://openrouter.ai/api/v1/`, (prefill is `OPENROUTER_API_KEY`,
    accept), → effect Fetch `{Name: openrouter, URL: …/v1, KeyEnv: OPENROUTER_API_KEY}`; `OnAgent(AgentModels,
    List [a/b c])`, type `c`, Enter → effect Save with Model `c`.
  - `TestConnectBadInputs`: name `a b`, URL `ftp://x`, keyEnv `sk-abc123` each keep the step and set the notices above.
  - `TestConnectRefusesKeyAsEnvName`: keyEnv `sk-proj-AbC` and `AbCdEf123` refused; `OR_KEY` and empty accepted.
  - `TestConnectNotInHistory`: after the flow, `s.Input.Hist` is unchanged.
  - `TestConnectEscCancels`: Esc at step 2 → `Connect == nil`, input empty.
  - `TestConnectFetchError`: `AgentModels` with Text `boom` → notice contains `boom`, typed `m` + Enter → Save.
  - `TestConnectSavedNote`: `AgentSaved` with Models containing `{or/c, or, OR_KEY}` → note has
    `Connected or.` and the key hint.
  - `TestConnectBusy`: Busy → `/connect` gives `busyNotice`; and Save at step 4 while Busy (a palette custom command
    started a turn) keeps the dialog with `busyNotice`.
- [ ] **Step 2:** `go test ./internal/tui/ -run Connect` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `go test ./internal/tui/` → PASS.
- [ ] **Step 5:** Commit `tui: /connect dialog`.

### Task 6: the Providers port — run loop and backend

**Files:**
- Modify: `internal/tui/ports.go`, `types.go` (`Options.Providers`), `turn.go` (`runEffects`), `run.go` if needed;
  `cmd/clicoder/tuibackend.go` (or a new `cmd/clicoder/tuiproviders.go`), `cmd/clicoder/tui.go`
- Create: `internal/tui/providers_test.go`, `cmd/clicoder/tuiproviders_test.go`

**Interfaces:**
- Produces:
  - ```go
    // Providers adds providers and switches models for the UI; cmd implements it with the Backend.
    type Providers interface {
        Fetch(ctx context.Context, baseURL, keyEnv string) ([]string, error)
        Save(name string, p Connect) ([]model.ModelChoice, error)
        Use(id string) error
    }
    ```
    (`Save` takes the dialog's `Connect`, which carries URL, KeyEnv and Model.)
  - Loop: `Effect.Use` → `Providers.Use` synchronously; an error becomes an `EntryErr`. `Effect.Fetch` → goroutine
    with a 10 s timeout under the loop's ctx, result sent as `AgentEvent{Kind: AgentModels}` on the agent channel.
    `Effect.Save` → `Providers.Save` synchronously, result fed to `OnAgent` as `AgentSaved`. With
    `Options.Providers == nil` these effects only note `not available`.
  - `tuiBackend`:
    - `Fetch`: `llm.OpenAI{BaseURL, Key: getenv(keyEnv), HTTP: shared client}.Models(ctx)`.
    - `Save`: `TryLock` on `b.mu` else `errTurnRunning`; `config.Save` adds/updates the provider (model appended
      once); then `b.extra[name] = …`; returns `llm.Choices(b.extra, os.Getenv)`.
    - `Use`: `TryLock` else `errTurnRunning`; `config.Save` sets `Model` and `PushRecent`; `b.cfg.Model = id`;
      when a session is open (`b.a != nil`) it ends like `Reset` (the next turn opens a new session with `id`).
- [ ] **Step 1: Failing tests**:
  - tui `TestRunUseModel` (fake Providers recording calls, `run` on a fake console): `/models`, pick → `Use` called
    with the id.
  - tui `TestRunConnectSaves`: full dialog on the fake console; fake `Fetch` returns `[m]`; `Save` called with name,
    URL, KeyEnv, Model `m`; the transcript shows `Connected`.
  - tui `TestFetchLateAfterCancel`: fake `Fetch` blocks until released; Esc; release → no popup, no notice.
  - cmd `TestUseWritesConfig`: `Use("p/x")` → `config.json` model `p/x`, recent `[p/x]`; with an open session the
    next `Turn` writes a new session file whose start model is `p/x`.
  - cmd `TestSaveProvider`: `Save("or", Connect{URL: u, KeyEnv: "OR_KEY", Model: "m"})` → config has the provider
    with models `[m]`, `b.extra["or"]` set, result contains `or/m`; the key value from env is nowhere in the file.
  - cmd `TestUseWhileTurnRuns`: with a turn blocked in the provider (`gateProvider` from `minors3a_test.go`),
    `Use` and `Save` return `errTurnRunning` at once.
- [ ] **Step 2:** `go test ./internal/tui/ ./cmd/clicoder/` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `go test ./internal/tui/ ./cmd/clicoder/` → PASS.
- [ ] **Step 5:** Commit `tui, cmd: the Providers port`.

### Task 7: docs, measure, full gate

**Files:**
- Modify: `README.md` (config.json example, `/connect`, `/models`, model order), `CLAUDE.md` (status: phase 3b
  built on branch), `docs/superpowers/backlog.md` (Next up; phase 3b measurements),
  `internal/config/load.go` help text if it names harness.json as the only default.

- [ ] **Step 1:** Update the docs.
- [ ] **Step 2:** Full gate: `golangci-lint fmt ./... && go vet ./... && go test ./... && golangci-lint run ./... &&
  go run ./tools/archcheck ./... && GOOS=linux golangci-lint run ./... && GOOS=darwin golangci-lint run ./...`
  → all pass. WSL: `tui`, `cmd`, `config`, `llm` test binaries pass on Linux.
- [ ] **Step 3:** Release build; idle RAM at the welcome screen and first frame (`BenchmarkFirstFrame`) recorded in
  the backlog; a scripted conhost run (job's `drive.exe`, a clicoder pid this session started, `HOME`/`USERPROFILE`
  pointed at a temp dir): `/connect` with a local `httptest`-like server is not possible without a key, so drive
  `/connect` to an unreachable URL (fetch error → type model) and `/models` (dimmed entry, switch).
- [ ] **Step 4:** Commit `docs: phase 3b`.
