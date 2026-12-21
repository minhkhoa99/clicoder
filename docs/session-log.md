# Session log format

One file per session: `.clicoder/sessions/<id>.jsonl`. The id is `YYYYMMDD-HHMMSS-xxxxxx`
(UTC time + 6 random hex chars), so ids sort by start time. One JSON object per line, appended
only, flushed at each step boundary. A half-written last line (crash) is dropped on the next open.

Source of truth: `internal/session/types.go`, `internal/model/types.go`. Enum values are numbers
and never change meaning: new ones are only appended.

## Event

```json
{"kind": 1, "at": "2026-12-20T04:05:06.789Z", "msg": {…}}
```

| Field | Type | Set on kinds |
|---|---|---|
| `kind` | number, below | all |
| `at` | RFC 3339 UTC time | all |
| `start` | Start | 0 |
| `msg` | Message | 1, 2, 3, 6, 7, 8 |
| `usage` | Usage | 2, 6 (model replies) |
| `stop` | number, StopReason (omitted when 0) | 2, 6 |
| `meta` | RequestMeta | 4 |
| `turn` | TurnEnd | 5 |
| `compact` | Compaction | 6 (the summary request of a compaction) |
| `link` | Link | 9 |
| `git` | GitState | 10 |
| `file` | FileBefore | 11 |
| `rewind` | Rewind | 12 |

| `kind` | Name | Replayed to the model | Meaning |
|---|---|---|---|
| 0 | start | – | session opened or resumed (one per launch) |
| 1 | user | yes | the user's message |
| 2 | assistant | yes | a model reply, kept as sent |
| 3 | tool results | yes | user message holding every `tool_result` of one step |
| 4 | request meta | – | fingerprint of the cached prefix, before each request |
| 5 | turn end | – | a turn's totals |
| 6 | discarded | no | model output logged but never replayed (refusal, empty reply, compaction request) |
| 7 | system | yes | mid-conversation system message (`<env>`: date, OS, root, git branch) |
| 8 | compaction | yes, as a new start | `msg` is the summary; history restarts from it |
| 9 | subagent | – | the `task` tool started a child session |
| 10 | git | – | code state the first task ran on, for `clicoder evolve` |
| 11 | file before | – | a file's content just before `edit` or `write` changed it, for `/undo` |
| 12 | rewind | – | `/undo` dropped a turn |

`Derive(events)` rebuilds the history sent to the model: messages of kinds 1, 2, 3, 7 in order,
restarting at each kind 8, leaving out every rewound turn. A turn starts at the first kind 1 event after the log's
start (kind 0) or a turn end (kind 5); a turn-end hook's message inside it does not start one. Turn N is the N-th
turn of the log (rewound ones counted) up to the next turn's start; rewinds add up. If the log ends with an assistant tool call that has no results
(crash), it adds `interrupted` error results; resuming logs them before the next request.

## Payloads

**Start**

| Field | Type | |
|---|---|---|
| `model`, `effort` | string | fixed for the session |
| `harnessHash` | string | hash of the harness the session started with |
| `cwd` | string | project root |
| `prefix` | Prefix | system sections, tools and skills, replayed on resume |
| `taskBudget` | number | 0 = none |
| `parent`, `profile` | string | set only in a subagent's log |

**Prefix**: `system` (string[]), `staticCount` (sections up to cache breakpoint 1),
`tools` (ToolSpec[]: `name`, `description`, `schema`), `skills` (name → body).

**Message**: `role` (0 user, 1 assistant, 2 system) and `blocks` (Block[]).

**Block**

| Field | Type | |
|---|---|---|
| `kind` | number | 0 text, 1 thinking, 2 tool_use, 3 tool_result |
| `text` | string | text, or a tool result's content |
| `toolId`, `toolName` | string | tool_use / tool_result |
| `input` | object | tool_use input |
| `isError` | bool | tool_result failed |
| `raw` | object | the provider's exact block (Anthropic), re-sent unchanged |

**Usage**: `input`, `output`, `cacheRead`, `cacheWrite` (tokens; `input` excludes cached tokens).

**StopReason**: 0 end_turn, 1 tool_use, 2 max_tokens, 3 refusal, 4 other.

**RequestMeta**: `prefixHash`, `toolsHash`, `series` (+1 per compaction).

**TurnEnd**

| Field | Type | |
|---|---|---|
| `status` | string | `done`, `cancelled`, `refused`, `max_tokens`, `empty` or `error: …` |
| `usage` | Usage | this turn's own tokens |
| `steps` | number | model calls in the turn |
| `test` | number | 0 none, 1 pass, 2 fail (last test command of the turn) |
| `sub` | Usage | subagent tokens of this turn, not in `usage` |

**Compaction**: `prompt` (the summary request), `usage`.

**Link**: `id` (the child session id), `profile`.

**GitState**: `head` (commit), `patch` (base64 of `git diff HEAD`, tracked files only),
`tooLarge` (diff over 1 MiB, not kept).

**FileBefore**: `path` (absolute), `content` (base64 bytes), `existed` (false: the call created the file),
`skipped` (over 1 MiB or unreadable: not kept, `/undo` cannot restore it), `dir` (a created file: the topmost
folder the call creates, removed again while empty), `shell` (instead of a file: a shell command was let through,
`/undo` cannot undo it; no `path`).

**Rewind**: `turn` (the turn dropped), `paths` (the files the undo restored).

## Example

```jsonl
{"kind":0,"at":"2026-12-20T04:00:00Z","start":{"model":"claude-opus-5-5","effort":"medium","harnessHash":"3f9a…","cwd":"/src/app","prefix":{…}}}
{"kind":10,"at":"2026-12-20T04:00:05Z","git":{"head":"089a206…"}}
{"kind":1,"at":"2026-12-20T04:00:05Z","msg":{"role":0,"blocks":[{"kind":0,"text":"run the tests"}]}}
{"kind":7,"at":"2026-12-20T04:00:05Z","msg":{"role":2,"blocks":[{"kind":0,"text":"<env>…</env>"}]}}
{"kind":4,"at":"2026-12-20T04:00:05Z","meta":{"prefixHash":"a1…","toolsHash":"b2…"}}
{"kind":2,"at":"2026-12-20T04:00:08Z","msg":{"role":1,"blocks":[{"kind":2,"toolId":"toolu_1","toolName":"shell","input":{"command":"go test ./..."},"raw":{…}}]},"usage":{"input":12,"output":40,"cacheRead":5100,"cacheWrite":0},"stop":1}
{"kind":3,"at":"2026-12-20T04:00:12Z","msg":{"role":0,"blocks":[{"kind":3,"toolId":"toolu_1","text":"ok  app 0.2s"}]}}
{"kind":5,"at":"2026-12-20T04:00:15Z","turn":{"status":"done","usage":{…},"steps":2,"test":1}}
```
