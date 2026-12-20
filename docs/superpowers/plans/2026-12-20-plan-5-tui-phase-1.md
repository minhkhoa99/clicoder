# Plan 5 — TUI phase 1: welcome screen, input box, status line

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `clicoder --tui` opens a full-screen UI with no AI yet:
- a centered welcome screen with the logo, the input box, the key hints, the cwd and the version;
- a multi-line input box that edits like readline, has history on ↑ and handles Shift+Enter, pastes and Vietnamese text;
- a chat view that echoes each sent message above the pinned input box, with a status line.

It redraws on resize and always restores the terminal on exit.

**Architecture:** New package `internal/tui` (level 1).
- **Pure core:**
  - input decoding (VT bytes and Windows key records give one `Event` type);
  - the line editor;
  - display width;
  - `Update(state, event)`;
  - `View(state) → Frame`;
  - `Paint(prev, next) → bytes`.
- **Thin IO edges:** raw mode per OS through `syscall` only, a reader goroutine, and the history file.
- **Wiring:** `cmd` starts the TUI only with `--tui`. The line REPL stays the default until phase 3 connects the agent.

**Tech Stack:** Go 1.25 stdlib only (`syscall`, `os/signal`, `unicode`, `unicode/utf16`, `encoding/json`). No new dependency. `stringer` for the `Key` enum.

**Spec:** `docs/superpowers/specs/2026-12-20-tui-design.md`. Binding sections: §2, §4.1, §4.2, §5 (palette, §5.1, the input box and status line of §5.2), §6, §13 item 1. Project rules: `CLAUDE.md` and `.claude/rules/*.md`.

## Global Constraints

- Standard library only; `golang.org/x/term` is not allowed either (spec §2).
- `type` declarations only in `types.go`, `enums.go`, `ports.go`, `errors.go` and `_test.go`.
- Size limits: file ≤ 250 lines, func ≤ 50 lines, nesting ≤ 3, params ≤ 4, line ≤ 120, gocognit ≤ 15.
- Run gofumpt via `golangci-lint fmt`.
- `internal/tui` is level 1. It imports no other `internal` package; `cmd` imports it.
- Pure funcs for decoding, editing, width, layout and paint. IO only in `term_*.go`, `vtreader.go`, `history.go` and `run.go`, and IO funcs take `context.Context` first where they block.
- Palette (spec §5), exact values:
  - background `#0a0a0a`;
  - input background `#1e1e1e`;
  - gray `#808080`;
  - white `#eeeeee`;
  - blue `#5c9cf5` (input border, Build agent);
  - orange `#f5a742` (Plan agent);
  - selection background `#fab283` with black text;
  - diff green `#7fd88f` and red `#e06c75`.
- Placeholder copy, exact: `Ask anything... "What is the tech stack of this project?"`.
- Hints, exact:
  - welcome screen: `tab agents   ctrl+p commands`, with `tab` and `ctrl+p` bold and the rest gray;
  - after the first Ctrl+C: `ctrl+c again to exit`.
- Ctrl+C:
  - input not empty: clear the input;
  - input empty: the first press arms exit for 2 seconds, and a second press within that time exits.
- A newline can be entered three ways, all of which must work: Shift+Enter, `ctrl+j`, and `\` right before the cursor followed by Enter (the `\` is replaced).
- The input box is 1–8 text rows; longer text scrolls so the cursor row stays visible.
- History file: `~/.clicoder/history.jsonl`, one `{"cwd":…,"text":…}` per line. Keep the last 500 entries for the cwd. When the file passes 2000 lines, rewrite it with its last 1000.
- Startup to first frame < 20 ms. Idle CPU 0: no timers while idle, except the one redraw when the Ctrl+C hint expires.

## Review Focus

1. **The terminal must never be left in raw mode or on the alternate screen.** This covers a panic in `Update`/`View` and a read error. → test `TestRunRestoresOnPanic` (Task 5).
2. **Tiny or odd sizes must not panic.** Sizes 0×0, 1×1, 10×3, and a width smaller than the logo; the welcome screen falls back to the plain word `clicoder`. → `TestViewTinySizes` (Task 4).
3. **A multi-line paste on Windows must not send the message.** An Enter that has more records after it in the same batch is a pasted newline. → `TestRecordsPasteEnter` (Task 2).
4. **Vietnamese with combining marks moves the cursor one letter at a time.** For example `"e\u0302\u0301"`. A wide CJK rune does not split at the last column. → `TestEditorCombiningMarks` (Task 3), `TestFrameWideAtEdge` (Task 1).
5. **Sequences and UTF-8 split across reads still decode once complete, and a lone ESC becomes Esc after 50 ms.** → `TestDecodeSplit` (Task 2), `TestVTReaderLoneEsc` (Task 5).

---

### Task 1: Package skeleton, width, frame, paint

**Files:**
- Create:
  - `internal/tui/types.go`, `internal/tui/enums.go` (with `key_string.go` generated);
  - `internal/tui/width.go`, `internal/tui/frame.go`, `internal/tui/style.go`, `internal/tui/paint.go`.
- Test: `internal/tui/width_test.go`, `internal/tui/frame_test.go`, `internal/tui/paint_test.go`.
- Modify:
  - `tools/archcheck/imports.go`: add `"tui": 1` to `levels`;
  - `CLAUDE.md`: Layout block line `internal/tui/      full-screen terminal UI: raw mode, input, layout, paint`, and add `tui` to the import-direction braces;
  - `.claude/rules/architecture.md`: add a table row `internal/tui` with owns "full-screen terminal UI: raw mode, input decoding, view state, layout, paint" and must not "hold agent state or import agent".

**Interfaces:**
- Produces (types.go):
  ```go
  type Color uint32 // 0 = terminal default; otherwise 1<<24 | 0xRRGGBB
  type Style struct { FG, BG Color; Bold, Dim, Italic, Underline bool }
  type Cell struct { Ch string; St Style } // Ch "" = right half of a wide cell; " " = blank
  type Frame struct { W, H int; Cells []Cell; CX, CY int } // CX < 0 hides the cursor
  ```
- Produces (enums.go):
  - `ColorMode` with `ColorTrue`, `Color256`.
  - `Key` (`//go:generate stringer -type=Key`):
    `KeyNone, KeyRune, KeyEnter, KeyTab, KeyBackspace, KeyDelete, KeyEsc, KeyUp, KeyDown, KeyLeft, KeyRight, KeyHome, KeyEnd, KeyPgUp, KeyPgDn, KeyPaste, KeyResize`.
  - `Mod` bit flags: `ModShift = 1, ModAlt = 2, ModCtrl = 4`.
  - `Action`: `ActNone, ActSubmit`.
- Produces (funcs):
  - `runeWidth(r rune) int`;
  - `strWidth(s string) int`;
  - `clusterEnd(rs []rune, i int) int` (the index after the cluster that starts at i);
  - `prevCluster(rs []rune, i int) int`;
  - `NewFrame(w, h int) *Frame`;
  - `(f *Frame) Text(x, y int, s string, st Style) int` (returns the next x);
  - `(f *Frame) Fill(x, y, w int, st Style)`;
  - `(f *Frame) String() string` (rows of plain text, right-trimmed, joined by `\n`);
  - `rgb(hex uint32) Color`;
  - `colorMode(goos string, getenv func(string) string) ColorMode`;
  - `sgr(st Style, m ColorMode) string`;
  - `Paint(prev, next *Frame, m ColorMode) []byte`;
  - theme vars in `style.go`, one per palette entry in Global Constraints: `colBG`, `colInputBG`, `colGray`, `colWhite`, `colBlue`, `colOrange`, `colSelBG`, `colGreen`, `colRed`.

- [ ] **Step 1: Write failing tests**

```go
func TestRuneWidth(t *testing.T) {
	cases := map[rune]int{'a': 1, 'ệ': 1, '\u0301': 0, '\u200d': 0, '中': 2, '😀': 2, 'ｱ': 1}
	for r, want := range cases { if got := runeWidth(r); got != want { t.Errorf("%U: %d, want %d", r, got, want) } }
}
func TestClusters(t *testing.T) {
	rs := []rune("ae\u0302\u0301b") // a, ế (decomposed), b
	if clusterEnd(rs, 1) != 4 || prevCluster(rs, 4) != 1 || strWidth(string(rs)) != 3 { t.Fatal(rs) }
}
func TestFrameText(t *testing.T) {
	f := NewFrame(6, 1)
	if x := f.Text(0, 0, "a中b", Style{}); x != 4 { t.Fatal(x) }
	if f.String() != "a中b" { t.Fatalf("%q", f.String()) }
}
func TestFrameWideAtEdge(t *testing.T) { // Review Focus 4
	f := NewFrame(3, 1)
	f.Text(0, 0, "ab中", Style{})
	if f.String() != "ab" || f.Cells[2].Ch != " " { t.Fatalf("%q", f.String()) }
}
func TestFrameCombining(t *testing.T) {
	f := NewFrame(3, 1)
	f.Text(0, 0, "e\u0302\u0301x", Style{})
	if f.Cells[0].Ch != "e\u0302\u0301" || f.Cells[1].Ch != "x" { t.Fatal(f.Cells) }
}
func TestColorMode(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if colorMode("windows", env(nil)) != ColorTrue || colorMode("linux", env(nil)) != Color256 ||
		colorMode("linux", env(map[string]string{"COLORTERM": "truecolor"})) != ColorTrue { t.Fatal() }
}
func TestPaintUnchanged(t *testing.T) {
	a, b := NewFrame(4, 2), NewFrame(4, 2)
	a.Text(0, 0, "hi", Style{}); b.Text(0, 0, "hi", Style{})
	if bytes.Contains(Paint(a, b, ColorTrue), []byte("hi")) { t.Fatal("repainted unchanged cells") }
}
func TestPaintChangedCell(t *testing.T) {
	a, b := NewFrame(6, 3), NewFrame(6, 3)
	b.Text(4, 2, "z", Style{FG: rgb(0xe06c75)})
	out := string(Paint(a, b, ColorTrue))
	if !strings.Contains(out, "\x1b[3;5H") || !strings.Contains(out, "38;2;224;108;117") ||
		!strings.Contains(out, "z") { t.Fatalf("%q", out) }
}
func TestPaintFull(t *testing.T) { // nil prev or new size: clear, then every row
	b := NewFrame(3, 2); b.CX = -1
	out := string(Paint(nil, b, Color256))
	if !strings.HasPrefix(out, "\x1b[?2026h") || !strings.Contains(out, "\x1b[2J") ||
		!strings.HasSuffix(out, "\x1b[?2026l") || strings.Contains(out, "\x1b[?25h") { t.Fatalf("%q", out) }
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tui/`
Expected: FAIL (build fails: undefined `runeWidth`, `NewFrame`, …).

- [ ] **Step 3: Implement**

`runeWidth`:
- 0 for `unicode.Mn`, `unicode.Me`, U+200B–U+200F, and U+FE00–U+FE0F;
- 2 for East Asian Wide and Fullwidth ranges (a small range table in `width.go`: Hangul Jamo, CJK, Hangul syllables, fullwidth forms, and emoji U+1F300–U+1FAFF);
- 1 for everything else (control runes never reach frames).

A cluster is one rune plus the zero-width runes after it.

`Text`:
- the zero-width runes of a cluster join its cell's `Ch`;
- a wide cluster writes `Ch` plus an empty-`Ch` cell to its right;
- if a wide cluster does not fit before `W`, write `" "` in its place and stop;
- text past `W` is dropped.

`Paint`:
- wrap the output in `\x1b[?2026h` … `\x1b[?2026l`, and send `\x1b[?25l` first;
- when `prev` is nil or a different size: `\x1b[H\x1b[2J` then every row;
- otherwise, for each changed run of cells, send `\x1b[row;colH` (1-based) and then the cells;
- send SGR only when the style changes: `\x1b[0m` then the attributes, with truecolor `38;2;r;g;b` / `48;2;r;g;b` or 256-color `38;5;n` (the nearest of the 6×6×6 cube or the gray ramp);
- end with `\x1b[0m`, then `\x1b[CY+1;CX+1H\x1b[?25h` when `CX >= 0`.

`colorMode`:
- `ColorTrue` when goos is `windows` (conhost with VT processing and Windows Terminal both take 24-bit color);
- `ColorTrue` when `COLORTERM` is `truecolor` or `24bit`, or when `WT_SESSION` is set;
- otherwise `Color256`.

Then run `go generate ./internal/tui/`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tui/ && go run ./tools/archcheck ./...`
Expected: PASS and `OK`.

- [ ] **Step 5: Commit**

```bash
git add internal/tui tools/archcheck/imports.go CLAUDE.md .claude/rules/architecture.md
git commit -m "feat(tui): frame, display width and diff painter"
```

---

### Task 2: Input decoding (VT bytes and Windows key records)

**Files:**
- Create: `internal/tui/decode.go`, `internal/tui/records.go`.
- Modify: `internal/tui/types.go`.
- Test: `internal/tui/decode_test.go`, `internal/tui/records_test.go`.

**Interfaces:**
- Consumes: `Key`, `Mod` (Task 1).
- Produces (types.go):
  ```go
  type Event struct { Key Key; Rune rune; Mod Mod; Text string; W, H int } // Text: KeyPaste; W,H: KeyResize
  type keyRecord struct { Down bool; VK uint16; Char uint16; Ctrl uint32 } // a Windows KEY_EVENT_RECORD, portable
  ```
- Produces (funcs):
  - `decodeVT(b []byte) (evs []Event, rest []byte)`: `rest` is an incomplete tail to prepend to the next read; a lone `ESC` is returned as rest;
  - `fromRecords(recs []keyRecord, more bool) []Event`: `more` means the console queue still had records after this batch.
- **Normal form, shared by both decoders:**
  - a Ctrl+letter is `{Key: KeyRune, Rune: 'c', Mod: ModCtrl}` (always lowercase);
  - Shift+Enter is `{Key: KeyEnter, Mod: ModShift}`;
  - a printable rune is `{Key: KeyRune, Rune: r}`;
  - Alt+x is `{Key: KeyRune, Rune: 'x', Mod: ModAlt}`.

- [ ] **Step 1: Write failing tests**

```go
func TestDecodeKeys(t *testing.T) {
	cases := []struct{ in string; want Event }{
		{"\r", Event{Key: KeyEnter}}, {"\n", Event{Key: KeyRune, Rune: 'j', Mod: ModCtrl}},
		{"\x03", Event{Key: KeyRune, Rune: 'c', Mod: ModCtrl}}, {"\x7f", Event{Key: KeyBackspace}},
		{"\t", Event{Key: KeyTab}}, {"\x1b[Z", Event{Key: KeyTab, Mod: ModShift}},
		{"\x1b[A", Event{Key: KeyUp}}, {"\x1bOB", Event{Key: KeyDown}},
		{"\x1b[1;5C", Event{Key: KeyRight, Mod: ModCtrl}}, {"\x1b[3~", Event{Key: KeyDelete}},
		{"\x1b[H", Event{Key: KeyHome}}, {"\x1b[4~", Event{Key: KeyEnd}}, {"\x1b[5~", Event{Key: KeyPgUp}},
		{"\x1b[13;2u", Event{Key: KeyEnter, Mod: ModShift}}, {"\x1b[99;5u", Event{Key: KeyRune, Rune: 'c', Mod: ModCtrl}},
		{"\x1b[27u", Event{Key: KeyEsc}}, {"\x1bx", Event{Key: KeyRune, Rune: 'x', Mod: ModAlt}},
		{"ệ", Event{Key: KeyRune, Rune: 'ệ'}},
	}
	for _, c := range cases {
		evs, rest := decodeVT([]byte(c.in))
		if len(evs) != 1 || evs[0] != c.want || len(rest) != 0 { t.Errorf("%q: %+v rest %q", c.in, evs, rest) }
	}
}
func TestDecodePaste(t *testing.T) {
	evs, _ := decodeVT([]byte("\x1b[200~a\r\nb\x1b[201~x"))
	if len(evs) != 2 || evs[0].Key != KeyPaste || evs[0].Text != "a\nb" || evs[1].Rune != 'x' { t.Fatal(evs) }
}
func TestDecodeSplit(t *testing.T) { // Review Focus 5
	for _, in := range []string{"\x1b[1;5", "\xe1\xbb", "\x1b[200~abc", "\x1b"} {
		evs, rest := decodeVT([]byte(in))
		if len(evs) != 0 || string(rest) != in { t.Errorf("%q: %v %q", in, evs, rest) }
	}
}
func TestRecordsKeys(t *testing.T) {
	recs := []keyRecord{
		{Down: true, VK: 0x0D, Char: '\r', Ctrl: 0x10},  // Shift+Enter
		{Down: true, VK: 0x43, Char: 0x03, Ctrl: 0x08},  // Ctrl+C
		{Down: true, VK: 0xE7, Char: 'ệ'},               // VK_PACKET from an IME (Unikey)
		{Down: false, VK: 0x41, Char: 'a'},              // key up: ignored
		{Down: true, VK: 0x25},                          // Left
		{Down: true, Char: 0xD83D}, {Down: true, Char: 0xDE00}, // surrogate pair → 😀
	}
	want := []Event{{Key: KeyEnter, Mod: ModShift}, {Key: KeyRune, Rune: 'c', Mod: ModCtrl},
		{Key: KeyRune, Rune: 'ệ'}, {Key: KeyLeft}, {Key: KeyRune, Rune: '😀'}}
	if got := fromRecords(recs, false); !slices.Equal(got, want) { t.Fatalf("%+v", got) }
}
func TestRecordsPasteEnter(t *testing.T) { // Review Focus 3
	recs := []keyRecord{{Down: true, Char: 'a'}, {Down: true, VK: 0x0D, Char: '\r'}, {Down: true, Char: 'b'}}
	got := fromRecords(recs, false)
	if len(got) != 3 || got[1] != (Event{Key: KeyPaste, Text: "\n"}) { t.Fatalf("%+v", got) }
	last := fromRecords([]keyRecord{{Down: true, VK: 0x0D, Char: '\r'}}, true)
	if last[0].Key != KeyPaste { t.Fatal("Enter with more queued must be a pasted newline") }
}
func TestRecordsAltGr(t *testing.T) { // Right Alt + Left Ctrl typing '@' is a rune, not Ctrl+@
	if got := fromRecords([]keyRecord{{Down: true, VK: 0x51, Char: '@', Ctrl: 0x01 | 0x08}}, false);
		len(got) != 1 || got[0] != (Event{Key: KeyRune, Rune: '@'}) { t.Fatal(got) }
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tui/ -run 'Decode|Records'`
Expected: FAIL (undefined `decodeVT`, `fromRecords`).

- [ ] **Step 3: Implement `decodeVT` (decode.go) and `fromRecords` (records.go)**

**`decodeVT`:**
- `ESC [` / `ESC O` sequences:
  - modifier param m becomes `Mod(m-1)`, with bit 1 = shift, bit 2 = alt, bit 4 = ctrl;
  - CSI `u` gives codepoint;mods. Codepoint 13 is Enter, 27 Esc, 9 Tab, 127 Backspace, and any other is a rune.
- Bytes 0x01–0x1a, other than `\t` and `\r`, are Ctrl+letter; `\n` is therefore Ctrl+J.
- `0x7f` and `0x08` are Backspace.
- Bracketed paste: normalize CRLF and lone CR to `\n`.
- An unknown complete sequence is dropped.

**`fromRecords`:**
- skip key-up records;
- a char ≥ 0x20 is a rune, whatever the Ctrl/Alt state (this covers AltGr);
- a char 0x01–0x1a with Ctrl held is Ctrl+letter;
- VKs: 0x08 Backspace, 0x09 Tab (Shift → ModShift), 0x0D Enter, 0x1B Esc, 0x21/0x22 PgUp/PgDn, 0x23 End, 0x24 Home, 0x25–0x28 Left/Up/Right/Down, 0x2E Delete;
- `Ctrl` bits: 0x01|0x02 Alt, 0x04|0x08 Ctrl, 0x10 Shift;
- join surrogate pairs with `utf16.DecodeRune`;
- an unmodified Enter becomes `{KeyPaste, "\n"}` when any later key-down record is in `recs`, or when `more` is set.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tui/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tui
git commit -m "feat(tui): decode VT input and Windows key records into one event type"
```

---

### Task 3: Line editor and history file

**Files:**
- Create: `internal/tui/editor.go`, `internal/tui/wrap.go`, `internal/tui/history.go`.
- Modify: `internal/tui/types.go`.
- Test: `internal/tui/editor_test.go`, `internal/tui/wrap_test.go`, `internal/tui/history_test.go`.

**Interfaces:**
- Consumes: `Event`, `Key`, `Mod`, `Action`, `clusterEnd`, `prevCluster`, `runeWidth` (Tasks 1–2).
- Produces (types.go):
  ```go
  type Editor struct { Buf []rune; Cur int; Hist []string; HistPos int; Draft []rune } // HistPos == len(Hist): not browsing
  type line struct{ Start, End int } // rune offsets into Buf of one wrapped row, End exclusive, "\n" not included
  type histEntry struct { Cwd string `json:"cwd"`; Text string `json:"text"` }
  ```
- Produces (funcs):
  - `(e Editor) Apply(ev Event) (Editor, Action)`;
  - `(e Editor) Text() string`;
  - `(e Editor) Sent() Editor`: clears Buf/Cur, appends the text to Hist (skipping an exact repeat of the last entry), and sets HistPos = len(Hist);
  - `wrapInput(buf []rune, w int) []line`: char wrap by display width, breaking at `\n`; an empty buffer gives one empty line;
  - `cursorRC(lines []line, buf []rune, cur int) (row, col int)`;
  - `wrapWords(s string, w int) []string`: word wrap for messages; a word longer than w is hard-broken;
  - `loadHistory(path, cwd string) ([]string, error)`: a missing file gives nil, nil;
  - `appendHistory(path, cwd, text string) error`: creates the parent dir.

- [ ] **Step 1: Write failing tests**

Test helpers live in `editor_test.go`:
- `typeText(e Editor, s string) Editor` applies a `KeyRune` event per rune;
- `key(k Key, m Mod) Event`.

```go
func TestEditorEnterSubmits(t *testing.T) {
	e, act := typeText(Editor{}, "hi").Apply(key(KeyEnter, 0))
	if act != ActSubmit || e.Text() != "hi" { t.Fatal(act, e.Text()) }
	if _, act := (Editor{}).Apply(key(KeyEnter, 0)); act != ActNone { t.Fatal("blank input submitted") }
	if _, act := typeText(Editor{}, "  \n ").Apply(key(KeyEnter, 0)); act != ActNone { t.Fatal("whitespace submitted") }
}
func TestEditorNewlines(t *testing.T) {
	for _, ev := range []Event{key(KeyEnter, ModShift), {Key: KeyRune, Rune: 'j', Mod: ModCtrl}, {Key: KeyPaste, Text: "\n"}} {
		e, act := typeText(Editor{}, "a").Apply(ev)
		if act != ActNone || e.Text() != "a\n" { t.Errorf("%+v: %q", ev, e.Text()) }
	}
	e, act := typeText(Editor{}, `a\`).Apply(key(KeyEnter, 0))
	if act != ActNone || e.Text() != "a\n" { t.Fatalf("backslash-enter: %q", e.Text()) }
}
func TestEditorPasteCRLF(t *testing.T) {
	e, _ := (Editor{}).Apply(Event{Key: KeyPaste, Text: "a\r\nb"})
	if e.Text() != "a\nb" || e.Cur != 3 { t.Fatal(e.Text(), e.Cur) }
}
func TestEditorCombiningMarks(t *testing.T) { // Review Focus 4
	e := typeText(Editor{}, "xe\u0302\u0301") // x + ế decomposed
	e, _ = e.Apply(key(KeyLeft, 0))
	if e.Cur != 1 { t.Fatal(e.Cur) }
	e, _ = e.Apply(key(KeyDelete, 0))
	if e.Text() != "x" { t.Fatalf("%q", e.Text()) }
	e = typeText(Editor{}, "e\u0302\u0301")
	e, _ = e.Apply(key(KeyBackspace, 0))
	if e.Text() != "" { t.Fatalf("%q", e.Text()) }
}
func TestEditorWordKeys(t *testing.T) {
	e := typeText(Editor{}, "foo bar baz")
	e, _ = e.Apply(Event{Key: KeyRune, Rune: 'w', Mod: ModCtrl})
	if e.Text() != "foo bar " { t.Fatalf("ctrl+w: %q", e.Text()) }
	e, _ = e.Apply(key(KeyLeft, ModCtrl))
	if e.Cur != 4 { t.Fatal("ctrl+left", e.Cur) }
	e, _ = e.Apply(Event{Key: KeyRune, Rune: 'k', Mod: ModCtrl})
	if e.Text() != "foo " { t.Fatalf("ctrl+k: %q", e.Text()) }
	e, _ = e.Apply(Event{Key: KeyRune, Rune: 'u', Mod: ModCtrl})
	if e.Text() != "" { t.Fatalf("ctrl+u: %q", e.Text()) }
}
func TestEditorHistory(t *testing.T) {
	e := Editor{Hist: []string{"one", "two"}, HistPos: 2}
	e = typeText(e, "dr")
	e, _ = e.Apply(key(KeyUp, 0)); if e.Text() != "two" { t.Fatal(e.Text()) }
	e, _ = e.Apply(key(KeyUp, 0)); if e.Text() != "one" { t.Fatal(e.Text()) }
	e, _ = e.Apply(key(KeyUp, 0)); if e.Text() != "one" { t.Fatal("past oldest", e.Text()) }
	e, _ = e.Apply(key(KeyDown, 0)); e, _ = e.Apply(key(KeyDown, 0))
	if e.Text() != "dr" { t.Fatalf("draft not restored: %q", e.Text()) }
}
func TestEditorUpMovesInsideMultiline(t *testing.T) {
	e := Editor{Hist: []string{"old"}, HistPos: 1}
	e = typeText(e, "ab")
	e, _ = e.Apply(key(KeyEnter, ModShift)); e = typeText(e, "c")
	e, _ = e.Apply(key(KeyUp, 0))
	if e.Text() != "ab\nc" || e.Cur != 1 { t.Fatal("up on row 2 must move to row 1 col 1", e.Cur) }
}
func TestEditorSent(t *testing.T) {
	e := typeText(Editor{Hist: []string{"x"}, HistPos: 1}, "x").Sent()
	if e.Text() != "" || len(e.Hist) != 1 || e.HistPos != 1 { t.Fatal(e) }
}
func TestWrapInput(t *testing.T) {
	ls := wrapInput([]rune("abcde\n中中"), 3)
	want := []line{{0, 3}, {3, 5}, {6, 7}, {7, 8}}
	if !slices.Equal(ls, want) { t.Fatal(ls) }
	if r, c := cursorRC(ls, []rune("abcde\n中中"), 8); r != 3 || c != 2 { t.Fatal(r, c) }
	if len(wrapInput(nil, 5)) != 1 { t.Fatal("empty buffer needs one row") }
}
func TestWrapWords(t *testing.T) {
	if got := wrapWords("hello big world", 9); !slices.Equal(got, []string{"hello big", "world"}) { t.Fatal(got) }
	if got := wrapWords("abcdefgh", 3); !slices.Equal(got, []string{"abc", "def", "gh"}) { t.Fatal(got) }
}
func TestHistoryFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "h", "history.jsonl")
	if h, err := loadHistory(p, "/a"); err != nil || h != nil { t.Fatal(h, err) }
	for _, s := range []string{"1", "2"} { must(t, appendHistory(p, "/a", s)) }
	must(t, appendHistory(p, "/b", "other"))
	if h, _ := loadHistory(p, "/a"); !slices.Equal(h, []string{"1", "2"}) { t.Fatal(h) }
}
func TestHistoryTrim(t *testing.T) {
	p := filepath.Join(t.TempDir(), "history.jsonl")
	for i := range 2001 { must(t, appendHistory(p, "/a", strconv.Itoa(i))) }
	h, _ := loadHistory(p, "/a")
	if len(h) != 500 || h[499] != "2000" { t.Fatal(len(h), h[len(h)-1]) }
	if n := countLines(t, p); n != 1000 { t.Fatal("file not rewritten to last 1000:", n) }
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tui/ -run 'Editor|Wrap|History'`
Expected: FAIL (undefined `Editor`, `wrapInput`, `loadHistory`).

- [ ] **Step 3: Implement**

**Editor keys:**
- KeyRune without Ctrl/Alt inserts at the cursor;
- Left/Right move by cluster;
- Ctrl+Left/Right move by word;
- Home/End go to the start/end of the current line (`\n`-separated);
- Backspace and Delete remove a cluster;
- Ctrl+W skips the spaces left of the cursor, then deletes back to the previous space or line start; Ctrl+U deletes to the line start; Ctrl+K deletes to the line end;
- keys not listed here (Tab, Esc, PgUp/PgDn, Alt+x) are ignored in phase 1;
- KeyPaste inserts its text with CRLF/CR normalized to `\n`.

**Up/Down:**
- browse history when the cursor is on the first/last logical line (split on `\n`, not wrapped);
- on entering history, save `Draft`; Down past the newest entry restores `Draft`;
- otherwise move to the same rune column on the neighbor line, clamped to its length.

**Enter:**
- if the rune before the cursor is `\`, replace it with `\n`;
- otherwise return `ActSubmit` when `strings.TrimSpace(Text()) != ""`.

**History file:**
- `loadHistory` reads every line and silently skips bad JSON lines;
- when there are more than 2000 lines, it rewrites the file with the last 1000 (temp file then rename);
- it returns the last 500 texts whose `cwd` matches.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tui/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tui
git commit -m "feat(tui): multi-line line editor with history"
```

---

### Task 4: State, Update and views (welcome, chat, input box, status line)

**Files:**
- Create: `internal/tui/app.go` (Update), `internal/tui/view.go` (View, statusText), `internal/tui/logo.go`, `internal/tui/welcome.go`, `internal/tui/chat.go`, `internal/tui/inputbox.go`.
- Modify: `internal/tui/types.go`.
- Test: `internal/tui/app_test.go`, `internal/tui/view_test.go`.

**Interfaces:**
- Consumes: everything from Tasks 1–3.
- Produces (types.go):
  ```go
  type Status struct { Tokens int; Cost float64; HasCost bool; Ctx, Cache float64 } // Ctx, Cache: 0..1
  type State struct {
  	W, H                            int
  	Input                           Editor
  	Msgs                            []string // sent messages, shown in the chat view (phase 1: echo only)
  	Agent, Model, Provider, Cwd, Version string
  	Status                          Status
  	QuitAt                          time.Time // armed by the first Ctrl+C on empty input
  }
  type Effect struct { Submit string; Quit bool }
  ```
- Produces (funcs):
  - `Update(s State, ev Event, now time.Time) (State, Effect)`;
  - `View(s State, now time.Time) *Frame`: welcome when `len(s.Msgs) == 0`, otherwise chat;
  - `inputHeight(s State, w int) int`;
  - `drawInput(f *Frame, s State, x, y, w int)`;
  - `statusText(st Status) string`;
  - `shortCwd(cwd, home string) string`.
- **Layout, exact:**
  - **Input box:** text rows (1–8), one blank row, then the agent row. Every row is filled with `colInputBG`, with `┃` in `colBlue` at column x.
    - Text starts at x+2, and the text width is w-3.
    - The agent row shows the agent name (bold, `colBlue` for Build and `colOrange` for Plan), two spaces, the model in `colWhite`, two spaces, then the provider in `colGray`.
    - With an empty input, the first text row shows the placeholder in `colGray`.
  - **Welcome screen:** box width `min(76, W-4)`, centered.
    - The block is logo (3 rows), one blank row, the box, then the hint row, centered vertically.
    - The hint is right-aligned to the box's right edge.
    - The cwd is at (1, H-1) and the version is right-aligned at H-1.
    - Fall back to one row with the plain word `clicoder` when `W < logoWidth+4`.
    - Drop the logo entirely when H is too small for the block plus 2 rows.
  - **Chat view:** the status line at H-1, and the box (full width minus 2, x = 1) right above it.
    - Messages fill the space above, bottom-anchored, oldest clipped.
    - Each message is `┃ ` in `colBlue` followed by `wrapWords(text, W-4)`, with one blank row between messages.
  - **Status line:** `statusText` on the left in `colGray`. On the right, `ctrl+c again to exit` while `now < QuitAt`.
  - **`statusText`:**
    - `"<tokens> tok · $<cost 3 decimals> · ctx <N>% · cache <N>%"`, where tokens ≥ 1000 print as `12.4k`;
    - the cost part is omitted when `!HasCost`.
  - **`shortCwd`:** replaces a leading home with `~`.
  - **Cursor:** the frame cursor is set to the editor cursor inside the box. Long input shows the last 8 rows that contain the cursor row.
- **Logo:** `logo.go` holds `var logoRows = [3]string{…}` and `const logoSplit` (the column where "cli" ends).
  - Draw the left part in `colGray` and the right part in `colWhite`.
  - The art is hand-drawn block letters spelling `clicoder`, ≤ 40 columns, with no copied font (spec §2).

- [ ] **Step 1: Write failing tests**

Test helpers in `app_test.go`:
- `st()` returns `State{W: 80, H: 24, Agent: "Build", Model: "claude-opus-5-5", Provider: "Anthropic", Cwd: "~/app", Version: "v0.1.0"}`;
- `t0 := time.Unix(1000, 0)`.

```go
func TestCtrlCTwiceQuits(t *testing.T) {
	c := Event{Key: KeyRune, Rune: 'c', Mod: ModCtrl}
	s, ef := Update(st(), c, t0)
	if ef.Quit || !s.QuitAt.After(t0) { t.Fatal("first ctrl+c must arm") }
	if _, ef = Update(s, c, t0.Add(time.Second)); !ef.Quit { t.Fatal("second within 2s must quit") }
	if _, ef = Update(s, c, t0.Add(3*time.Second)); ef.Quit { t.Fatal("after 2s it re-arms instead") }
}
func TestCtrlCClearsInput(t *testing.T) {
	s := st(); s.Input = typeText(Editor{}, "abc")
	s, ef := Update(s, Event{Key: KeyRune, Rune: 'c', Mod: ModCtrl}, t0)
	if ef.Quit || s.Input.Text() != "" || !s.QuitAt.IsZero() { t.Fatal(s.Input.Text(), s.QuitAt) }
}
func TestSubmitEchoes(t *testing.T) {
	s := st(); s.Input = typeText(Editor{}, "hello")
	s, ef := Update(s, key(KeyEnter, 0), t0)
	if ef.Submit != "hello" || !slices.Equal(s.Msgs, []string{"hello"}) || s.Input.Text() != "" { t.Fatal(ef, s.Msgs) }
}
func TestResize(t *testing.T) {
	if s, _ := Update(st(), Event{Key: KeyResize, W: 100, H: 30}, t0); s.W != 100 || s.H != 30 { t.Fatal(s.W, s.H) }
}
func TestViewWelcome(t *testing.T) {
	f := View(st(), t0)
	out := f.String()
	for _, want := range []string{`Ask anything... "What is the tech stack of this project?"`,
		"Build  claude-opus-5-5  Anthropic", "tab agents   ctrl+p commands", "~/app", "v0.1.0"} {
		if !strings.Contains(out, want) { t.Errorf("missing %q in\n%s", want, out) }
	}
	rows := strings.Split(out, "\n")
	if !strings.HasSuffix(rows[23], "v0.1.0") || !strings.HasPrefix(strings.TrimLeft(rows[23], " "), "~/app") { t.Fatal(rows[23]) }
	if f.CX < 0 { t.Fatal("cursor hidden on welcome screen") }
}
func TestViewNarrowFallsBackToWord(t *testing.T) {
	s := st(); s.W = 30
	if !strings.Contains(View(s, t0).String(), "clicoder") { t.Fatal("no plain title") }
}
func TestViewTinySizes(t *testing.T) { // Review Focus 2
	for _, wh := range [][2]int{{0, 0}, {1, 1}, {10, 3}, {20, 5}} {
		s := st(); s.W, s.H = wh[0], wh[1]
		View(s, t0) // must not panic
		s.Msgs = []string{"x"}
		View(s, t0)
	}
}
func TestViewChat(t *testing.T) {
	s := st(); s.Msgs = []string{"first", "second"}; s.Status = Status{Tokens: 12400, Ctx: 0.09, Cache: 0.81}
	rows := strings.Split(View(s, t0).String(), "\n")
	if !strings.Contains(rows[23], "12.4k tok · ctx 9% · cache 81%") { t.Fatalf("status: %q", rows[23]) }
	if !strings.Contains(rows[22], "Build  claude-opus-5-5  Anthropic") { t.Fatalf("agent row: %q", rows[22]) }
	if !strings.Contains(strings.Join(rows[:20], "\n"), "┃ second") { t.Fatal("message not shown") }
}
func TestViewQuitHint(t *testing.T) {
	s := st(); s.Msgs = []string{"x"}; s.QuitAt = t0.Add(time.Second)
	if !strings.Contains(View(s, t0).String(), "ctrl+c again to exit") { t.Fatal("hint missing") }
	if strings.Contains(View(s, t0.Add(2*time.Second)).String(), "ctrl+c again") { t.Fatal("hint not expired") }
}
func TestInputGrowsToEightRows(t *testing.T) {
	s := st(); s.Msgs = []string{"x"}
	s.Input = typeText(Editor{}, strings.Repeat("line\n", 20)+"end")
	if h := inputHeight(s, 78); h != 8+2 { t.Fatal(h) }
	f := View(s, t0)
	if !strings.Contains(f.String(), "end") || f.CY != 21-1 { t.Fatalf("cursor row %d\n%s", f.CY, f.String()) }
}
func TestStatusText(t *testing.T) {
	if got := statusText(Status{Tokens: 999, Cost: 0.0314, HasCost: true}); got != "999 tok · $0.031 · ctx 0% · cache 0%" {
		t.Fatal(got)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tui/ -run 'Ctrl|Submit|Resize|View|Input|Status'`
Expected: FAIL (undefined `Update`, `View`, `State`).

- [ ] **Step 3: Implement Update and the views as specified in the Interfaces block**

Update rules:
- KeyResize sets W, H;
- Ctrl+C follows Global Constraints, arming with `QuitAt = now.Add(2*time.Second)`;
- any other key clears `QuitAt`, then `Input.Apply`;
- `ActSubmit` appends to Msgs, sets `Input = Input.Sent()` and `Effect.Submit`.

Keep every func ≤ 50 lines: split the welcome layout into a block-height calc and a draw step. Clamp all negative widths and heights to 0 before drawing.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tui/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tui
git commit -m "feat(tui): welcome screen, chat view, input box and status line"
```

---

### Task 5: Terminal edges and the run loop

**Files:**
- Create:
  - `internal/tui/ports.go`, `internal/tui/errors.go`;
  - `internal/tui/vtreader.go`, `internal/tui/run.go`;
  - `internal/tui/term_windows.go`;
  - `internal/tui/term_unix.go` (`//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly`);
  - `internal/tui/termios_linux.go`;
  - `internal/tui/termios_bsd.go` (`//go:build darwin || freebsd || netbsd || openbsd || dragonfly`);
  - `internal/tui/term_other.go` (all other GOOS: `openConsole` returns `ErrNotTerminal`).
- Test: `internal/tui/run_test.go`, `internal/tui/vtreader_test.go`.

**Interfaces:**
- Consumes: `Update`, `View`, `Paint`, `colorMode`, `loadHistory`, `appendHistory`, `decodeVT`, `fromRecords`, `State`, `Effect` (Tasks 1–4).
- Produces (ports.go):
  ```go
  // console is the terminal: raw mode is on from openConsole until Restore.
  type console interface {
  	Size() (w, h int, err error)
  	Read() ([]Event, error) // blocks; KeyResize events carry the new size
  	Write(p []byte) (int, error)
  	Restore() error
  }
  ```
- Produces (errors.go): `ErrNotTerminal = errors.New("not a terminal")`.
- Produces (per-OS consts in `term_*.go`): `enterExtra`, `leaveExtra` — `""` on Windows and other GOOS, the Unix sequences below on Unix. `run` writes `\x1b[?1049h`+`enterExtra` on entry and `leaveExtra`+`\x1b[0m\x1b[?25h\x1b[?1049l` on exit.
- Produces (types.go):
  ```go
  type Options struct {
  	Model, Provider, Cwd, Version string
  	Home   string // user home: history file and "~"; "" = no history
  	Getenv func(string) string
  }
  ```
- Produces (funcs):
  - `Run(ctx context.Context, o Options) error`: opens the real console; returns `ErrNotTerminal` when stdin or stdout is not one;
  - `run(ctx context.Context, c console, o Options, clock func() time.Time) error`;
  - `vtEvents(ctx context.Context, in io.Reader, out chan<- Event, escWait time.Duration)`.
- **Sequences, exact:**
  - enter: `\x1b[?1049h`; on Unix also `\x1b[?2004h\x1b[>1u`;
  - leave, always written on every exit path: on Unix `\x1b[<u\x1b[?2004l` first, then `\x1b[0m\x1b[?25h\x1b[?1049l`.

- [ ] **Step 1: Write failing tests**

`run_test.go` defines `fakeConsole`:
- `evs chan []Event`;
- `out bytes.Buffer`;
- `restored bool`;
- `panicOnRead bool`;
- `Size()` returns 80, 24.

```go
func TestRunEchoAndQuit(t *testing.T) {
	c := newFake(); home := t.TempDir()
	c.send(typeEvents("hi")...); c.send(key(KeyEnter, 0))
	ctrlC := Event{Key: KeyRune, Rune: 'c', Mod: ModCtrl}; c.send(ctrlC, ctrlC)
	err := run(context.Background(), c, Options{Model: "m", Cwd: "/p", Home: home, Getenv: func(string) string { return "" }},
		func() time.Time { return t0 })
	out := c.out.String()
	if err != nil || !c.restored || !strings.HasPrefix(out, "\x1b[?1049h") || !strings.HasSuffix(out, "\x1b[?1049l") ||
		!strings.Contains(out, "hi") { t.Fatalf("err %v restored %v out %q", err, c.restored, out) }
	if h, _ := loadHistory(filepath.Join(home, ".clicoder", "history.jsonl"), "/p"); !slices.Equal(h, []string{"hi"}) {
		t.Fatal("history not saved", h)
	}
}
func TestRunRestoresOnPanic(t *testing.T) { // Review Focus 1
	c := newFake(); c.panicOnRead = true
	defer func() {
		if recover() == nil { t.Fatal("panic swallowed") }
		if !c.restored || !strings.HasSuffix(c.out.String(), "\x1b[?1049l") { t.Fatal("terminal not restored") }
	}()
	_ = run(context.Background(), c, Options{Getenv: func(string) string { return "" }}, time.Now)
}
func TestRunCtxCancel(t *testing.T) {
	c := newFake(); ctx, cancel := context.WithCancel(context.Background()); cancel()
	if err := run(ctx, c, Options{Getenv: func(string) string { return "" }}, time.Now); err != nil || !c.restored {
		t.Fatal(err, c.restored)
	}
}
func TestVTReaderLoneEsc(t *testing.T) { // Review Focus 5
	r, w := io.Pipe(); out := make(chan Event, 8)
	go vtEvents(context.Background(), r, out, 50*time.Millisecond)
	w.Write([]byte("\x1b"))
	if ev := <-out; ev.Key != KeyEsc { t.Fatal(ev) }
	w.Write([]byte("\x1b[")); time.Sleep(10 * time.Millisecond); w.Write([]byte("A"))
	if ev := <-out; ev.Key != KeyUp { t.Fatal("split arrow", ev) }
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tui/ -run 'Run|VTReader'`
Expected: FAIL (undefined `run`, `vtEvents`).

- [ ] **Step 3: Implement `run` and `vtEvents`**

**`run`:**
- write the enter sequences;
- `defer` a func that, on any return or panic, writes the leave sequences, calls `Restore` and re-panics;
- build the initial State: Agent `Build`, Status zero, size from `Size()`;
- paint the first frame;
- then load history into `Input.Hist` (`HistPos = len`), so startup does not wait on the file;
- one goroutine loops on `c.Read()` and forwards each batch over a channel; it recovers a panic and sends it to the loop, which re-panics on the main goroutine so the deferred restore runs;
- **the loop:**
  - on each batch, run `Update` for every event;
  - on `Effect.Submit`, call `appendHistory`; on a write error, ignore it;
  - on `Effect.Quit`, return nil;
  - then `View` and `Paint(prev, next, mode)`;
  - while `QuitAt` is in the future, keep one `time.Timer` for it and redraw when it fires;
  - `ctx.Done()` returns nil.

**`vtEvents`:**
- one goroutine copies reads into a byte channel;
- the main select appends the bytes, decodes them and keeps `rest`;
- if `rest` is exactly `ESC`, it arms an `escWait` timer; on expiry it emits `KeyEsc` and clears `rest`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tui/`
Expected: PASS.

- [ ] **Step 5: Implement the platform consoles**

**`term_windows.go`:**
- Use `syscall.NewLazyDLL("kernel32.dll")` procs: `GetConsoleMode`, `SetConsoleMode`, `ReadConsoleInputW`, `GetNumberOfConsoleInputEvents`, `GetConsoleScreenBufferInfo`, `GetConsoleOutputCP`, `SetConsoleOutputCP`. Handles come from `syscall.GetStdHandle(syscall.STD_INPUT_HANDLE / STD_OUTPUT_HANDLE)`.
- A `GetConsoleMode` failure on either handle gives `ErrNotTerminal`.
- **Input mode:**
  - `(old &^ (0x1|0x2|0x4|0x200)) | 0x8 | 0x80`, which removes processed, line, echo and VT input, and adds window input and extended flags;
  - keep `0x40` QuickEdit as it was (the mouse comes in a later phase);
  - VT input must stay **off**, or Shift state is lost.
- **Output mode:** `old | 0x1 | 0x4 | 0x8` (processed, VT processing, no auto return).
- **Code page:** save it, then `SetConsoleOutputCP(65001)`.
- **Records:** read up to 128 into `[128]struct{ Type uint16; _ uint16; Data [16]byte }`.
  - KEY_EVENT (1) decodes `Data` little-endian into `keyRecord`: Down = uint32 at 0, VK at 6, Char at 10, Ctrl = uint32 at 12.
  - WINDOW_BUFFER_SIZE_EVENT (4) becomes `KeyResize` with `Size()`.
  - `more` = `GetNumberOfConsoleInputEvents > 0`.
  - After each batch, compare `Size()` with the last size and add a `KeyResize` if it changed (spec §6.4 fallback for terminals that send no size records; no timer).
- **Size:** `srWindow` from `GetConsoleScreenBufferInfo`: Right-Left+1 by Bottom-Top+1.
- `Restore` sets back both modes and the code page.

**`term_unix.go`:**
- `syscall.Syscall(SYS_IOCTL, fd, ioctlGet/ioctlSet, &termios)`, with:
  - `termios_linux.go`: `ioctlGet = syscall.TCGETS`, `ioctlSet = syscall.TCSETS`;
  - `termios_bsd.go`: `TIOCGETA` / `TIOCSETA`.
- **Raw mode** (like cfmakeraw):
  - Iflag `&^= IGNBRK|BRKINT|PARMRK|ISTRIP|INLCR|IGNCR|ICRNL|IXON`;
  - Oflag `&^= OPOST`;
  - Lflag `&^= ECHO|ECHONL|ICANON|ISIG|IEXTEN`;
  - Cflag `&^= CSIZE|PARENB`, then `|= CS8`;
  - `Cc[VMIN]=1`, `Cc[VTIME]=0`.
- **Size:** `TIOCGWINSZ` into `struct{ Row, Col, X, Y uint16 }`.
- **Read:** one channel fed by `vtEvents(ctx, os.Stdin, …, 50ms)` and by `signal.Notify(…, syscall.SIGWINCH)`. A SIGWINCH becomes a `KeyResize` with the new size.

**Both platforms:** `Run` = `openConsole()` then `run(ctx, c, o, time.Now)`.

- [ ] **Step 6: Cross-compile and run the suite**

Run:

```
go vet ./... && go test ./internal/tui/ && GOOS=linux go build ./... && GOOS=darwin go build ./... && GOOS=freebsd go build ./... && GOOS=windows go build ./...
```

Expected: all succeed.

- [ ] **Step 7: Commit**

```bash
git add internal/tui
git commit -m "feat(tui): raw-mode consoles for Windows and Unix and the event loop"
```

---

### Task 6: Wire `clicoder --tui`, version, docs, manual check

**Files:**
- Modify:
  - `internal/config/types.go` (`TUI bool`) and `internal/config/load.go`: flag `tui`, help `full-screen UI (preview: phase 1, no AI yet)`;
  - `internal/llm/router.go`: `ProviderName`;
  - `cmd/clicoder/main.go`: `var version = "dev"`, and the `--tui` branch before the subcommand/REPL path;
  - `.github/workflows/release.yml`: ldflags `"-s -w -X main.version=$GITHUB_REF_NAME"`;
  - `README.md`: a flags-table row `--tui` = `full-screen UI (preview, no AI yet)`;
  - `docs/superpowers/backlog.md`: a line under Verify with the measured startup and RAM.
- Create: `cmd/clicoder/tui.go`.
- Test: `internal/config/load_test.go` (append), `internal/llm/router_test.go` (append), `cmd/clicoder/tui_test.go`.

**Interfaces:**
- Consumes: `tui.Run`, `tui.Options`, `tui.ErrNotTerminal` (Task 5).
- Test helpers shared across test files: `key`, `typeText` (editor_test.go); `st`, `t0` (app_test.go); `must`, `countLines` (history_test.go); `newFake`, `typeEvents` (run_test.go).
- Produces:
  - `llm.ProviderName(modelID string) string`: `"Anthropic"` for ids without `/`; `"OpenAI"`, `"DeepSeek"` and `"Gemini"` for the built-in prefixes; any other prefix as written;
  - `tuiOptions(cfg config.Config) (tui.Options, error)` in `cmd/clicoder/tui.go`, which:
    - takes the model from `cmp.Or(cfg.Model, h.Settings.Model)` with `h` from `harness.Load(cfg.Home, cfg.Root)`;
    - sets `Provider` = `llm.ProviderName(model)`, `Cwd` = `cfg.Root`, `Version` = `version`, `Home` = `cfg.Home`, `Getenv` = `os.Getenv`;
  - `runTUI(ctx context.Context, cfg config.Config) error`: `tuiOptions`, then `tui.Run`.

- [ ] **Step 1: Write failing tests**

```go
func TestLoadTUIFlag(t *testing.T) { // internal/config
	c, err := Load([]string{"--tui"}, func(string) string { return "" })
	if err != nil || !c.TUI { t.Fatal(c.TUI, err) }
}
func TestProviderName(t *testing.T) { // internal/llm
	for id, want := range map[string]string{"claude-opus-5-5": "Anthropic", "openai/gpt-5": "OpenAI",
		"deepseek/deepseek-chat": "DeepSeek", "gemini/gemini-3-pro": "Gemini", "ollama/qwen3": "ollama"} {
		if got := ProviderName(id); got != want { t.Errorf("%s: %s", id, got) }
	}
}
func TestTUIOptions(t *testing.T) { // cmd/clicoder: model from the embedded harness when no flag
	o, err := tuiOptions(config.Config{Root: t.TempDir()})
	if err != nil || o.Model != "claude-opus-5-5" || o.Provider != "Anthropic" || o.Version != "dev" { t.Fatal(o, err) }
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/config/ ./internal/llm/ ./cmd/clicoder/ -run 'TUI|ProviderName'`
Expected: FAIL (unknown flag `-tui`, undefined `ProviderName`, `tuiOptions`).

- [ ] **Step 3: Implement**

`main`:
- after `config.Load` and before the subcommand handling, `if cfg.TUI { err = runTUI(ctx, cfg) }`;
- on error, print `clicoder: <err>` and exit 1;
- `ErrNotTerminal` prints `clicoder: --tui needs a terminal`.

- [ ] **Step 4: Run the full gate**

Run:

```
golangci-lint fmt ./... && go generate ./... && go vet ./... && go test -count=1 ./... && golangci-lint run ./... && go run ./tools/archcheck ./...
```

Expected:
- every package `ok`;
- the lint output, written to a file and grepped, says `0 issues.`;
- archcheck prints `OK`.

- [ ] **Step 5: Manual check and measurement (Windows)**

1. Build and install: `CGO_ENABLED=0 go install -trimpath -ldflags "-s -w -X main.version=v0.0.0-tui1" ./cmd/clicoder`.
2. In Windows Terminal, run `clicoder --tui` and check each of these:
   - the welcome screen is centered;
   - typing works;
   - Vietnamese (Unikey) shows and deletes one letter at a time;
   - Shift+Enter, Ctrl+J and `\`+Enter each add a line;
   - pasting 3 lines does not send;
   - Enter sends and the chat view shows the message;
   - ↑ recalls it;
   - resizing redraws;
   - Ctrl+C twice exits and the old screen comes back.
3. Repeat the same checks in `cmd.exe` (conhost).
4. Measure RAM and startup: in PowerShell, run `Start-Process clicoder -ArgumentList '--tui'`, wait 2 s, then `(Get-Process clicoder).WorkingSet64/1MB` and `PrivateMemorySize64/1MB`.
5. Measure render speed: add `BenchmarkFirstFrame` (View plus a full Paint at 200×50) in `view_test.go`, then run `go test -bench FirstFrame ./internal/tui/`. Expected: < 2 ms per op.
6. Record the numbers in `docs/superpowers/backlog.md` under Verify. Expected: RAM < 30 MB.

- [ ] **Step 6: Commit**

```bash
git add internal/config internal/llm cmd/clicoder .github/workflows/release.yml README.md docs/superpowers/backlog.md internal/tui
git commit -m "feat(cmd): clicoder --tui preview (phase 1) and version from release tag"
```

---

## Rulings made while writing this plan

- **The TUI sits behind `--tui` until phase 3.** In phases 1 and 2 it has no AI, so making it the default would break plain `clicoder`. Cost if wrong: one flag to remove in phase 3.
- **The full Ctrl+C rule (clear the input, then twice to exit) comes in phase 1, not phase 2.** Phase 1 needs a way to exit, and building a single-press exit only to replace it would be wasted work.
- **History loads after the first frame is painted**, so the file read never counts against the < 20 ms startup.
- **Phase 1 keeps QuickEdit and does not enable mouse input.** The mouse belongs to phase 4, where its user-chosen default "on" is implemented.
