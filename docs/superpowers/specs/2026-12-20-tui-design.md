# Thiết kế: giao diện TUI cho clicoder

Ngày: 2026-12-20. Trạng thái: chờ duyệt (đã qua review của người build; 2 câu người dùng đã trả lời).
Gốc: yêu cầu của người dùng (5 giai đoạn, giao diện kiểu OpenCode / Claude Code) và lựa chọn **A**
(tự viết bằng thư viện chuẩn Go, không framework TUI).

## 1. Mục đích

Hôm nay `clicoder` là REPL theo dòng: in chữ chạy dần, hỏi duyệt bằng `y/n`, band chi phí sau mỗi lượt.
Người dùng muốn trải nghiệm toàn màn hình như OpenCode / Claude Code: màn chào, ô nhập ghim ở đáy,
bảng lệnh `/`, chọn file `@`, shell `!`, Markdown có tô màu, khối tool gọn, diff màu, hỏi quyền 3 lựa chọn,
nhiều provider, lệnh tùy chỉnh. Phải giữ được mục tiêu gốc của dự án: khởi động < 20 ms, RAM lúc rảnh
< 30 MB, ít token, chạy native trên Windows.

## 2. Mục tiêu / Không làm / Cấm

**Mục tiêu**
- Đủ 5 giai đoạn của yêu cầu; mỗi giai đoạn chạy thử được độc lập.
- Khởi động tới khi vẽ xong màn chào < 20 ms; RAM rảnh < 30 MB; CPU rảnh = 0 (không vòng lặp bận).
- Windows Terminal, conhost (cmd.exe cũ), và terminal Linux/macOS phổ biến đều dùng được.
- Tiếng Việt (có dấu, kể cả dấu tổ hợp) hiển thị và gõ đúng độ rộng.

**Không làm**
- Không chép logo, màu thương hiệu hay tên của OpenCode / Claude Code. Bố cục giống, nhận diện riêng.
- Không làm theme có thể đổi (một bảng màu tối cố định; để vòng sau).
- Không làm LSP, MCP, chia sẻ phiên, đa cửa sổ.

**Cấm**
- Không thêm thư viện ngoài thư viện chuẩn (luật dự án). Kể cả `golang.org/x/term`: raw mode tự làm
  bằng `syscall` theo từng hệ điều hành (xem §6.1).
- Không phá prompt cache: đổi agent (Build/Plan) giữa phiên không được đổi danh sách tool hay system prompt.
- Không ghi API key ra file cấu hình.

## 3. Các cách đã cân nhắc (người dùng chọn A)

| Cách | Khởi động / RAM | Đánh đổi |
|---|---|---|
| **A. Tự viết, thư viện chuẩn** | ~10–15 ms / ~10–15 MB | Nhanh, nhẹ nhất, giữ luật dự án. Phải tự viết ô nhập, vẽ màn hình, Markdown, tô màu. Nhiều code nhất. |
| B. Bubble Tea + Lip Gloss + Glamour | ~20–40 ms / ~20–35 MB | Có sẵn widget và Markdown; +6–8 MB file chạy; Glamour khởi tạo chậm; phá luật "chỉ thư viện chuẩn". |
| C. Ink (Node/React) hoặc OpenTUI | ~200 ms+ / 80–150 MB | Ngược hẳn mục tiêu nhẹ. Loại. |

Chọn **A**: chỉ A giữ được < 20 ms / < 30 MB và luật thư viện chuẩn.

Trong A còn một lựa chọn cách vẽ, do Claude quyết theo yêu cầu (màn chào toàn màn hình, ô nhập luôn ở đáy,
bấm để mở khối tool):
- **Toàn màn hình (alternate screen), như OpenCode** — chọn. App tự quản lý cuộn, tự vẽ lại khi đổi kích thước.
- Nội tuyến (in vào scrollback, chỉ vẽ lại vùng đáy), như Claude Code — loại: ô nhập không ghim ở đáy khi
  màn còn trống, và khối đã cuộn vào scrollback không bấm mở được nữa.

## 4. Kiến trúc

### 4.1 Gói mới `internal/tui` (cấp 1, ngang `ui`)

Sở hữu: chế độ raw của terminal, đọc phím/chuột, trạng thái màn hình (không phải trạng thái agent),
dàn trang, vẽ, Markdown, tô màu cú pháp, diff, so khớp mờ. Không import gói `internal` nào ngoài `model`.

`internal/ui` giữ nguyên làm chế độ dòng (REPL cũ) cho khi stdin/stdout không phải terminal
(pipe, script, test) hoặc khi có cờ `--plain`. Probe của `evolve` không đổi.

`archcheck`: thêm `"tui": 1`. `cmd` nối `tui` với `agent`. `evolve` có thể import `tui` (đi xuống) nếu
chuyển `diff.go` của evolve sang `tui` — người build quyết, xem §12.

### 4.2 Lõi thuần, IO ở rìa

```
phím/chuột/resize/sự kiện agent ──► Update(state, msg) ──► state mới (thuần)
                                     View(state, w, h) ──► Frame (lưới ô: rune, kiểu, độ rộng) (thuần)
                                     Diff(frameCũ, frameMới) ──► byte ANSI tối thiểu (thuần)
rìa IO: term_windows.go / term_unix.go (raw mode, đọc input, kích thước), writer ra stdout
```

- Một goroutine sự kiện duy nhất sở hữu `state`. Agent chạy trong goroutine riêng; mọi thứ nó báo
  (chữ, tool, xin duyệt) đi qua một channel vào vòng sự kiện.
- Vẽ theo sự kiện, gộp tối đa ~60 khung/giây khi đang stream. Không có timer khi rảnh
  (trừ phương án dự phòng §6.4).
- Lịch sử hội thoại lưu dạng thô (text + khối) và bộ nhớ đệm dòng đã gói theo độ rộng hiện tại;
  chỉ dựng các dòng nằm trong khung nhìn.

### 4.3 Thay đổi ở gói khác

| Gói | Thay đổi |
|---|---|
| `agent` | `Sink` thêm `OnToolDone(name, input, output, err)` (≤ 3 phương thức). `Decide` hỏi cả `edit`/`write` (§9.2). Chế độ Plan (§8). `/compact` thủ công: hàm `Compact(ctx)` dùng lại `maybeCompact`. |
| `tool` | Tool mới: `write`, `glob`, `list` (theo skill `new-tool`). `shell` giữ tên `shell`; hiển thị là "Bash". Trước khi `edit`/`write` ghi file: báo nội dung cũ để log phục vụ `/undo` (§10). |
| `session` | Thêm cuối enum: `KindFileBefore` (nội dung file trước khi sửa), `KindRewind` (lùi về trước lượt N). `Derive` bỏ các message sau điểm lùi. |
| `harness` | Đọc `AGENTS.md` ở gốc dự án vào prefix (sau `tools.md`, được cache). Đọc lệnh tùy chỉnh (§11). |
| `config` | Đọc/ghi `~/.clicoder/config.json` (§9.1). |
| `llm` | `Router` nhận thêm provider từ config ngoài 3 provider có sẵn. |
| `cmd` | Chọn TUI hay REPL; biến `version` (gán bằng `-ldflags -X main.version=…` trong release workflow, mặc định `dev`); mở/đổi phiên ngay trong tiến trình cho `/new`, `/sessions`. |

## 5. Màn hình

Bảng màu (cố định, nền tối): nền `#0a0a0a`, nền ô nhập `#1e1e1e`, xám chữ phụ `#808080`, trắng `#eeeeee`,
xanh dương (viền ô nhập, tên agent Build) `#5c9cf5`, cam (agent Plan) `#f5a742`, nền dòng chọn
cam nhạt `#fab283` chữ đen, xanh lá diff `#7fd88f`, đỏ diff `#e06c75`. Truecolor khi terminal báo
`COLORTERM=truecolor`/`24bit` hoặc chạy trong Windows Terminal (`WT_SESSION`); ngược lại hạ xuống 256 màu.

### 5.1 Màn chào (chưa có hội thoại)

> Layout, nhãn chế độ và gợi ý phím đã đổi: xem `2026-12-20-tui-modes-layout-design.md` §3 (thắng phần dưới).

```
                                                                    
              ▄▀▀ █   ▀█▀ ▄▀▀ ▄▀▄ █▀▄ █▀▀ █▀▄                        
              █   █    █  █   █ █ █ █ █▀  █▀▄                        
              ▀▀▀ ▀▀▀ ▀▀▀ ▀▀▀  ▀  ▀▀  ▀▀▀ ▀ ▀                        
                                                                    
         ┃ Ask anything... "What is the tech stack of this project?"
         ┃                                                          
         ┃ Build  claude-opus-5-5  Anthropic                        
                                         tab agents   ctrl+p commands
                                                                    
 ~/projects/app                                                 v0.1.0
```

- Mọi thứ căn giữa theo chiều ngang và dọc. Logo: "cli" màu xám, "coder" màu trắng. Chữ khối do Claude
  vẽ (không chép font của ai). Terminal hẹp hơn logo + 4 cột: thay logo bằng chữ `clicoder` thường.
- Ô nhập: viền trái `┃` xanh dương, nền `#1e1e1e`. Rộng `min(76, w-4)`.
- Dòng 2 trong ô: tên agent (màu của agent), model id (trắng), provider (xám).
- Dưới ô, căn phải: `tab` **đậm** + ` agents` xám, `ctrl+p` **đậm** + ` commands` xám.
- Góc dưới trái: thư mục hiện tại, rút `$HOME` thành `~`. Góc dưới phải: `version`.

### 5.2 Màn hội thoại

```
 ┃ sửa test hỏng trong parser                                         
                                                                    
   Lỗi do so sánh `<` thay vì `<=`. Sửa:                             
                                                                    
   ▸ Read internal/parse/scan.go                                     
   ▾ Edit internal/parse/scan.go                                     
       41   -  if i < n {                                            
       41   +  if i <= n {                                           
   ▸ Bash go test ./internal/parse/   ✓                              
                                                                    
   Xong. Test qua.                                                   
                                                                    
 ┃ |                                                                 
 ┃ Build  claude-opus-5-5  Anthropic                                 
 12.4k tok · $0.031 · ctx 9% · cache 81%              esc interrupt   
```

- Tin người dùng: viền trái `┃` màu agent lúc gửi. Trả lời AI: stream, render Markdown (§7).
- Khối tool: một dòng `▸ <Tên> <tham số chính>`; tên hiển thị: `Read`, `Write`, `Edit`, `Glob`, `Grep`,
  `Bash`, `List`, `Skill`, `Task`. Tham số chính: đường dẫn, pattern hoặc lệnh (cắt `…` theo độ rộng).
  Kết quả: `✓`/`✗` cuối dòng. Bấm chuột vào khối hoặc `ctrl+o` (khối tool gần nhất; lần nữa: tất cả) để
  mở `▾`, hiện output (tối đa 200 dòng, còn lại `… N dòng nữa`).
- `Edit`/`Write`: khi mở hiện diff màu (xanh `+`, đỏ `-`, số dòng của file, 2 dòng ngữ cảnh).
  Mặc định khối Edit/Write **mở sẵn** (diff là thứ người dùng cần thấy); khối khác đóng.
- Ô nhập luôn ở đáy, cao 1–8 dòng theo nội dung (dài hơn thì cuộn trong ô). Dưới ô là status line:
  token phiên (vào+ra), chi phí (chỉ model có giá), `ctx N%` (input lần cuối / cửa sổ ngữ cảnh), `cache N%`,
  và gợi ý bên phải theo trạng thái (`esc interrupt` khi AI chạy; `ctrl+c again to exit` sau Ctrl+C đầu).
- Cuộn hội thoại: bánh xe chuột, `PgUp/PgDn`, `ctrl+home/end`. Đang ở đáy thì tự cuộn theo stream;
  đã cuộn lên thì giữ nguyên và hiện `↓ new` ở góc.
- Hỏi quyền: §9.2.

## 6. Terminal và bàn phím

### 6.1 Raw mode, không thư viện ngoài

- **Windows** (`term_windows.go`): `kernel32` qua `syscall.NewLazyDLL`. Input dùng `ReadConsoleInputW`
  (bản ghi phím có trạng thái Shift/Ctrl/Alt, chuột, đổi kích thước) — đây là cách PSReadLine phân biệt
  Shift+Enter trong cả conhost lẫn Windows Terminal. Mode vào: tắt `ENABLE_LINE_INPUT`,
  `ENABLE_ECHO_INPUT`, `ENABLE_PROCESSED_INPUT`, `ENABLE_QUICK_EDIT_MODE` (cần `ENABLE_EXTENDED_FLAGS`);
  bật `ENABLE_WINDOW_INPUT`, `ENABLE_MOUSE_INPUT`. Mode ra: bật `ENABLE_VIRTUAL_TERMINAL_PROCESSING`.
  Đặt output code page UTF-8 (`SetConsoleOutputCP(65001)`), trả lại khi thoát.
- **Linux / macOS** (`term_unix.go`): termios qua `syscall` (`TCGETS`/`TCSETS` trên Linux,
  `TIOCGETA`/`TIOCSETA` trên BSD/macOS — một file nhỏ cho mỗi họ). Input là chuỗi VT; bật bracketed paste
  (`ESC[?2004h`), chuột SGR (`ESC[?1000h ESC[?1006h`), và giao thức bàn phím kitty (`ESC[>1u`) để nhận
  Shift+Enter là `ESC[13;2u` ở terminal hỗ trợ. Đổi kích thước: `SIGWINCH`.
- Vào alternate screen (`ESC[?1049h`), ẩn con trỏ hệ thống khi vẽ. Khôi phục **mọi thứ** khi thoát,
  khi panic (defer + recover trong `main`), và khi tạm dừng cho `/editor` hay `!lệnh` tương tác.
- Ctrl+C trong raw mode đến dưới dạng phím, không phải tín hiệu; `os/signal` chỉ còn dùng cho chế độ dòng.

### 6.2 Bộ giải mã input (thuần)

`Decode([]byte) ([]Event, rest []byte)` cho VT; `fromRecords([]inputRecord) []Event` cho Windows. Cả hai
ra cùng kiểu `Event{Key, Rune, Mod, Mouse, Paste, Resize}`. Chuỗi ESC đứng một mình > 50 ms = phím Esc.

Dán trên Windows (không có bracketed paste khi đọc bản ghi): khi một Enter đến mà trong hàng đợi còn bản ghi
khác (`GetNumberOfConsoleInputEvents > 0`), coi Enter đó là xuống dòng, không phải gửi. Dán nhiều dòng vì vậy
không gửi nhầm.

### 6.3 Phím tắt

| Phím | Hành động |
|---|---|
| Enter | gửi (popup đang mở: chọn mục) |
| Shift+Enter | xuống dòng. Dự phòng luôn chạy: `ctrl+j`, và `\` ngay trước Enter |
| Shift+Tab | đổi chế độ quyền `ask → auto-edit → plan` (`bypass` khi mở bằng `--yes`); popup `@` đang mở: hoàn tất đường dẫn. Xem `2026-12-20-tui-modes-layout-design.md` |
| Ctrl+P | bảng lệnh (cùng danh sách với `/`, thêm các hành động không có slash) |
| Esc | AI đang chạy: dừng lượt. Popup/hộp thoại mở: đóng. |
| Ctrl+C | ô nhập có chữ: xóa ô. AI đang chạy: dừng lượt. Ô trống: lần 1 hiện `ctrl+c again to exit`, lần 2 trong 2 giây: thoát. |
| ↑ / ↓ | ô nhập 1 dòng (hoặc con trỏ ở dòng đầu/cuối): lịch sử câu đã gửi; nhiều dòng: di chuyển con trỏ |
| Ctrl+O | mở/đóng khối tool |
| PgUp/PgDn, bánh xe | cuộn hội thoại |
| ←→, Home/End, Ctrl+←/→, Ctrl+W, Ctrl+U, Ctrl+K, Backspace, Delete | sửa chữ như readline |

Lịch sử câu đã gửi: `~/.clicoder/history.jsonl`, 500 mục gần nhất, theo thư mục dự án.

Windows Terminal: Shift+Enter đã hoạt động nhờ `ReadConsoleInputW`. Terminal Linux/macOS không hỗ trợ
giao thức kitty: dùng `ctrl+j` hoặc `\`+Enter; `/help` ghi rõ điều này.

### 6.4 Đổi kích thước

Windows: bản ghi `WINDOW_BUFFER_SIZE_EVENT`. Nếu một terminal không gửi bản ghi này thì kiểm tra lại kích thước
mỗi 500 ms **chỉ khi** vừa có input hoặc đang stream (không thức dậy khi rảnh hoàn toàn).
Unix: `SIGWINCH`. Đổi kích thước → gói lại dòng, vẽ lại toàn bộ.

### 6.5 Độ rộng ký tự

`width(r rune) int` (thuần): dấu tổ hợp (`unicode.Mn`, `Me`) và ZWJ = 0; Đông Á rộng/toàn khổ và emoji = 2
(bảng phạm vi nhúng trong code, nhỏ); còn lại = 1. Chuỗi emoji ZWJ tính gần đúng — chấp nhận.
Gõ tiếng Việt bằng Unikey/EVKey (dựng sẵn hoặc tổ hợp) phải hiển thị và di chuyển con trỏ đúng: con trỏ
nhảy theo cụm ký tự (rune gốc + các dấu tổ hợp theo sau), không theo rune.

## 7. Markdown và tô màu cú pháp (thuần)

- Render theo dòng: chỉ các dòng đã hoàn chỉnh được render; dòng đang stream dở hiện thô cho tới khi có `\n`.
  Khối code chưa đóng vẫn tô màu theo ngôn ngữ đã khai báo.
- Hỗ trợ: tiêu đề `#`–`###` (đậm, `#` trắng sáng), **đậm**, *nghiêng*, `code` nội tuyến (nền xám),
  khối code có rào ``` (nền `#141414`, nhãn ngôn ngữ), danh sách `-`/`*`/`1.` lồng, trích dẫn `>`,
  liên kết (chữ gạch chân + URL xám; dùng OSC 8 nếu terminal hỗ trợ), đường kẻ `---`, bảng (căn cột,
  cột quá rộng thì cắt `…`).
- Tô màu: bộ tách từ dùng bảng (từ khóa, chuỗi, comment, số, kiểu) cho Go, JS/TS, Python, Rust, Java/C#/C/C++,
  JSON, YAML, Bash/PowerShell, SQL, HTML/CSS, diff. Ngôn ngữ không biết: không tô.

## 8. Agent Build / Plan

> Đã thay: Plan là một chế độ quyền, không còn là agent. Xem `2026-12-20-tui-modes-layout-design.md` §2.
> Phần dưới còn đúng về dòng chế độ đầu tin người dùng (phase 3) và việc subagent kế thừa chế độ.

- **Build**: được sửa file và chạy lệnh (theo quyền §9.2).
- **Plan**: chỉ đọc và lập kế hoạch. `edit`/`write` bị từ chối với thông báo cho model
  `Plan mode is read-only; ask the user to switch to Build (Tab)`; `shell` luôn hỏi người dùng
  (bỏ qua danh sách `allow` và `--yes`, vì lệnh có thể ghi file).
- Giữ cache: **không** đổi tool hay system prompt khi đổi agent. Khi agent của lượt khác lượt trước, thêm
  một dòng ngắn vào đầu tin người dùng (nằm trong log): `[Plan mode: read-only. Explore and reply with a plan;
  do not edit files.]` hoặc `[Build mode: you may edit files and run commands.]`.
- Agent mặc định khi mở: Build. Tab chỉ đổi agent cho lượt kế tiếp.
- Chế độ nằm trong `agent.Config` (`Plan bool`) và được truyền xuống subagent của tool `task`: subagent trong
  Plan cũng không sửa được file và `shell` của nó cũng phải hỏi. Tin đầu của subagent mang dòng chế độ
  (phiên con mới nên không ảnh hưởng cache của phiên cha). *(Claude quyết, sau review.)*

## 9. Kết nối AI và quyền

### 9.1 Provider và `~/.clicoder/config.json`

```json
{
  "model": "claude-opus-5-5",
  "providers": {
    "openrouter": { "baseURL": "https://openrouter.ai/api/v1", "keyEnv": "OPENROUTER_API_KEY",
                    "models": ["anthropic/claude-opus-5-5", "qwen/qwen3-coder"] },
    "ollama":     { "baseURL": "http://localhost:11434/v1", "models": ["qwen3:8b"] }
  },
  "recent": ["claude-opus-5-5", "ollama/qwen3:8b"],
  "mouse": true
}
```

- **Chuột** *(người dùng chọn)*: bật mặc định — bấm mở khối tool, bánh xe cuộn. Bôi đen để copy: Shift+kéo
  (Windows Terminal và đa số terminal). `"mouse": false` tắt hẳn: copy tự nhiên, dùng Ctrl+O và PgUp/PgDn.
  `/help` ghi rõ cách copy.

- Model id dạng `<provider>/<model>` như hiện nay; provider có sẵn (`anthropic`, `openai`, `deepseek`,
  `gemini`) luôn có, config thêm provider tương thích OpenAI. Tên trùng provider có sẵn: config ghi đè
  `baseURL`.
- **Key không bao giờ ghi vào file.** `keyEnv` là tên biến môi trường; bỏ trống = không cần key (Ollama).
- `/connect`: hộp thoại 4 bước — tên, base URL, tên biến môi trường chứa key (gợi ý `<TÊN>_API_KEY`),
  model. Bước model thử `GET {baseURL}/models` để liệt kê; lỗi thì cho gõ tay. Lưu config. Nếu biến môi trường
  chưa có, hiện lệnh cần chạy (`setx NAME "<key>"` trên Windows, `export` trên Unix) và nhắc mở lại terminal.
- `/models`: danh sách chọn có lọc mờ — gần đây trước, rồi model của từng provider có key. Model không có
  key bị mờ kèm `(no key: NAME)`.
- **Đổi model giữa phiên** *(người dùng chọn)*: chọn model khác trong `/models` khi phiên đã có hội thoại thì
  mở phiên mới với model đó; phiên cũ còn trong `/sessions`. Mỗi phiên vẫn cố định một model (giữ cache,
  không phải chuyển đổi thinking giữa provider). Mở lại phiên cũ qua `/sessions` dùng model của phiên đó,
  không báo lỗi như `--resume` với `--model` khác. Phiên còn trống thì đổi model tại chỗ.
- Thứ tự chọn model khi mở: `--model` > `CLICODER_MODEL` > `config.json` > `harness.json`.

### 9.2 Hỏi quyền

> Hỏi hay không giờ theo chế độ quyền (`ask` / `auto-edit` / `plan` / `bypass`), xem
> `2026-12-20-tui-modes-layout-design.md` §2. Hộp hỏi bên dưới không đổi.

Hỏi trước khi `edit`, `write`, `shell` chạy (thay quyết định cũ "sửa file tự do": yêu cầu mới muốn hỏi cả
khi ghi file). Chỉ áp dụng trong TUI: `agent.Config.AskEdits` (TUI bật). REPL dòng giữ như cũ (sửa file tự do)
và probe của `evolve` không đổi — nếu `Decide` hỏi ở mọi nơi thì probe (luôn từ chối) sẽ không sửa được file nào.
*(Claude quyết, sau review.)* Danh sách `deny` vẫn chặn trước; `allow` vẫn cho `shell` chạy thẳng; `--yes` bỏ hỏi (trừ Plan).

```
 ┌ Edit internal/parse/scan.go ─────────────────────────────┐
 │   41   -  if i < n {                                      │
 │   41   +  if i <= n {                                     │
 │                                                           │
 │ ▸ 1 Allow once                                            │
 │   2 Always allow edits this session                       │
 │   3 Deny  (tab: add a reason)                             │
 └───────────────────────────────────────────────────────────┘
```

- Hộp nằm ngay trên ô nhập; ô nhập tạm khóa. Phím `1/2/3`, `↑↓`+Enter; Esc = Deny.
- Xem trước: Edit/Write hiện diff (TUI đọc file hiện tại để dựng diff — chỉ đọc); Bash hiện lệnh đầy đủ.
- "Always allow": với `edit`/`write` = mọi lần sửa file trong phiên này; với `shell` = mẫu
  `<hai từ đầu của lệnh>*` (vd `npm test*`) trong phiên này, hiện rõ mẫu trên nhãn. Mẫu này vẫn đi qua kiểm tra
  ký tự an toàn và cờ nguy hiểm hiện có của `Decide`. Chỉ giữ trong phiên, không ghi file.
- Deny kèm lý do: lý do được gửi cho model trong kết quả tool.

## 10. Lệnh `/`

| Lệnh | Làm gì |
|---|---|
| `/help` | phím tắt, lệnh, ghi chú Shift+Enter |
| `/agents` | chọn Build / Plan (giống Tab) |
| `/models` | §9.1 |
| `/connect` | §9.1 |
| `/new` | phiên mới (phiên cũ còn trong `/sessions`) |
| `/sessions` | danh sách phiên của dự án (mới nhất trước, lọc mờ theo câu đầu); Enter = mở tiếp trong TUI |
| `/compact` | tóm tắt ngay (dùng cơ chế compaction có sẵn) |
| `/clear` | xóa màn hình hiển thị; hội thoại và ngữ cảnh model giữ nguyên |
| `/editor` | tạm rời TUI, mở `$VISUAL`/`$EDITOR` (mặc định `notepad` trên Windows, `vi` nơi khác) với nội dung ô nhập; đóng editor thì nạp lại vào ô |
| `/init` | gửi model một prompt dựng sẵn: đọc dự án rồi viết `AGENTS.md` (lệnh build/test, cấu trúc, quy ước) |
| `/undo` | hoàn tác lượt gần nhất (bên dưới) |
| `/exit` | thoát |

**Popup `/`**: hiện khi `/` là ký tự đầu ô nhập; nằm ngay trên ô nhập; hai cột (tên | mô tả xám, cắt `…`);
dòng chọn nền cam nhạt chữ đen; tối đa 10 dòng, có thanh cuộn `┃` ở mép phải khi nhiều hơn; lọc mờ theo chữ
gõ sau `/`; ↑↓ chọn, Enter chạy, Tab điền tên, Esc đóng. Lệnh tùy chỉnh nằm chung danh sách.

**Lọc mờ** (thuần): khớp chuỗi con theo thứ tự, không phân biệt hoa thường; điểm cộng cho ký tự liền nhau,
đầu từ, đầu chuỗi; hòa điểm thì tên ngắn trước.

**`/undo`**: trước khi `edit`/`write` ghi, nội dung cũ của file (hoặc "chưa tồn tại") được ghi vào log
(`KindFileBefore`, bỏ qua file > 1 MiB và báo không hoàn tác được). `/undo` khôi phục mọi file lượt cuối đã sửa,
ghi `KindRewind`, đưa câu của lượt đó trở lại ô nhập. `Derive` bỏ các message của lượt bị lùi. Lệnh `shell`
không hoàn tác được — hộp xác nhận nói rõ nếu lượt có chạy lệnh.
Chi tiết *(Claude quyết, sau review)*:
- Gọi `/undo` nhiều lần: mỗi lần lùi thêm một lượt. `KindRewind{Turn N}` nghĩa là "bỏ lượt N"; `Derive` bỏ mọi
  lượt có rewind trỏ tới, các rewind chỉ cộng dồn, không lồng nhau.
- Sửa file của subagent (tool `task`) trong lượt đó cũng được hoàn tác: `KindFileBefore` của phiên con được đọc
  qua liên kết `KindSubagent` có sẵn.
- File đã bị đổi sau lượt đó (người dùng hay lệnh `!` sửa): hộp xác nhận liệt kê các file này; người dùng chọn
  tiếp tục (ghi đè) hoặc hủy.
- Lượt có compaction ở giữa, hoặc lượt nằm trước một compaction: từ chối với `cannot undo past a compaction`. Đây là ngoại lệ có chủ đích của luật "không bỏ
message": log vẫn chỉ ghi thêm, phần đầu hội thoại không đổi nên cache và thinking không hỏng.

## 11. `@`, `!` và lệnh tùy chỉnh

- **`@`**: gõ `@` (đầu ô hoặc sau khoảng trắng) mở popup đường dẫn, lọc mờ theo chữ sau `@`. Danh sách file lấy
  lần đầu khi cần: `git ls-files` nếu là repo git, ngược lại duyệt thư mục bỏ qua `.git`, `node_modules`, `.venv`,
  `.clicoder`, tối đa 20 000 file. Chọn thì chèn `@đường/dẫn`. Khi gửi: mỗi `@đường/dẫn` tồn tại được đính kèm nội
  dung vào tin (cùng giới hạn cắt như tool `read`); thư mục thì đính danh sách file.
- **`!`**: `!` đầu dòng → chạy lệnh shell ngay (người dùng tự gõ nên không hỏi quyền, `deny` vẫn áp dụng), hiện
  thành khối `Bash` trong hội thoại. Output (đã cắt) được thêm vào đầu tin kế tiếp gửi model:
  `The user ran: <lệnh>\n<output>`. Lệnh tương tác (cần stdin) không hỗ trợ; có giới hạn thời gian như tool `shell`.
- **Lệnh tùy chỉnh**: file `.md` trong `<dự án>/.clicoder/commands/` và `~/.clicoder/commands/`; tên file (không
  đuôi) = tên lệnh; dự án ghi đè toàn cục khi trùng tên; lệnh có sẵn thắng lệnh tùy chỉnh (cảnh báo một lần).
  Frontmatter tùy chọn:
  ```
  ---
  description: Review the current diff
  ---
  Review the uncommitted changes. Focus on $ARGUMENTS.
  ```
  `$ARGUMENTS` = phần chữ sau tên lệnh. Nội dung sau khi thay được gửi như tin người dùng. Chỉ đọc file ở mức một
  thư mục; tên chỉ gồm `a-z 0-9 - _`.

## 12. Để lại cho người build

- Cách chia file trong `tui` (giữ luật 250 dòng/file, 50 dòng/hàm).
- Chuyển `evolve/diff.go` sang `tui` hay viết diff riêng.
- Bảng phạm vi ký tự rộng, bảng từ khóa tô màu.
- Hình chữ khối của logo (giữ ~3 dòng cao, ≤ 40 cột).
- Cách sinh tên phiên trong `/sessions` (câu đầu của người dùng, cắt).

## 13. Giai đoạn (mỗi giai đoạn dừng cho người dùng chạy thử)

1. **Màn chào + ô nhập + status line** (chưa AI): raw mode 2 nền tảng, giải mã input, ô nhập nhiều dòng có sửa chữ,
   lịch sử ↑, màn chào, vẽ khung, resize, thoát sạch. Gửi tin chỉ hiện lại tin trong khung hội thoại.
2. **Bảng lệnh `/` + phím tắt**: popup, lọc mờ, Ctrl+P, Tab đổi agent, Ctrl+C hai lần, Esc, `@` popup (chưa đính kèm),
   `/help`, `/exit`, `/clear`, `/editor`, `/agents`, lệnh tùy chỉnh `.md` với `$ARGUMENTS` (chuyển từ giai đoạn 5
   lên theo yêu cầu người dùng, 2026-12-20).
3. **Kết nối AI, stream, Markdown**: nối agent, hiển thị stream, Markdown + tô màu, cuộn, status line token,
   config.json, `/connect`, `/models`, `/new`, `/compact`, `/init`, AGENTS.md, Plan mode.
4. **Tools + hỏi quyền + diff**: tool `write`/`glob`/`list`, khối tool, Ctrl+O/chuột, hộp quyền 3 lựa chọn, diff,
   `@` đính kèm, `!` shell, `/undo`.
5. **Phiên**: `/sessions` mở lại phiên trong TUI.

Mỗi giai đoạn một plan riêng trong `docs/superpowers/plans/`.

## 14. Kiểm thử

- Lõi thuần test bảng: giải mã input (chuỗi VT, bản ghi Windows), sửa chữ, độ rộng/gói dòng (tiếng Việt, CJK,
  emoji), lọc mờ, Markdown → dòng có kiểu, tô màu, diff, dàn trang theo kích thước (golden frame dạng chữ),
  `Diff(frame, frame)`.
- Rìa IO: chạy với bộ đọc/ghi giả; test tích hợp mở TUI trên pipe giả, gửi phím, so khung cuối.
- Hiệu năng: đo khởi động tới khung đầu và RAM rảnh trên Windows sau giai đoạn 1 và 3; ghi vào backlog.
- Thử tay mỗi giai đoạn trên Windows Terminal và cmd.exe (conhost).
