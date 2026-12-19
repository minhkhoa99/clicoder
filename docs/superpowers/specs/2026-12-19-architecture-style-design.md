# Thiết kế: Kiến trúc & phong cách code — cliCoder

Ngày: 2026-12-19 · Trạng thái: đã duyệt (2026-12-19) · Bổ sung: 2026-12-19-harness-design.md (đã duyệt)

## 1. Mục đích

CLI coding agent kiểu opencode nhưng nhẹ hơn:

- Khởi động nhanh (mục tiêu < 20ms), RAM thấp (mục tiêu < 30MB khi rảnh).
- Kiểm soát token: AI trả lời ý chính, bỏ phần thừa; input gọn.
- Chạy native Windows (và build chéo Linux/macOS).
- Code ngắn gọn, dễ đọc, clean.

Tài liệu này chỉ chốt **kiến trúc + phong cách code**. Tính năng cụ thể
(nhà cung cấp AI, bộ tool, giao diện) bàn ở vòng thiết kế sau.

## 2. Mục tiêu / Không làm / Cấm

- **Mục tiêu:** mỗi package một việc rõ; file nhỏ; tách định nghĩa khỏi logic; ít phụ thuộc.
- **Không làm (giai đoạn này):** TUI phức tạp, plugin hệ thống, đa người dùng.
- **Cấm (thất bại dù chạy được):** framework nặng, nhiều tầng trừu tượng vô ích,
  file/hàm dài khó đọc, định nghĩa type lẫn trong file logic.

## 3. Các cách đã cân nhắc

| Cách | Đánh đổi | Kết quả |
|---|---|---|
| **A. Package theo chức năng + lõi thuần** | Gọn, đúng chuẩn Go, ranh giới đủ rõ | **Đã chọn** |
| B. Clean/Hexagonal 4 tầng | Ranh giới chặt nhưng nhiều boilerplate, mapper, interface thừa | Loại: ngược mục tiêu gọn |
| C. Một package `main` phẳng | Nhanh lúc đầu, rối khi > ~3k dòng | Loại: không mở rộng được |

Ngôn ngữ: **Go 1.24** (người dùng chọn; máy đã có `go1.24.4`).

## 4. Cấu trúc thư mục

```
cmd/clicoder/main.go     // đọc flag, nối các phần, chạy. Không logic.
internal/model/          // DTO + enum dùng chung (Message, Role, Usage...). Không import package nội bộ nào.
internal/agent/          // vòng lặp agent: gửi → gọi tool → gửi lại
internal/llm/            // HTTP + stream SSE, mỗi provider 1 file
internal/tool/           // read, grep, edit, bash — mỗi tool 1 file
internal/budget/         // giới hạn token, cắt output tool, đếm usage
internal/ui/             // in terminal (ANSI thuần)
internal/config/         // đọc config/env
tools/archcheck/         // bộ kiểm tra luật kiến trúc (mục 6)
docs/
```

Chiều phụ thuộc (một chiều, không vòng):

```
cmd → agent → {llm, tool, budget, ui, config} → model
```

**Lõi thuần:** dựng request, cắt output, tính token, chuyển trạng thái agent
là hàm thuần (không IO). IO (mạng, file, shell, terminal) chỉ ở rìa.

## 5. Luật tách định nghĩa (yêu cầu của người dùng)

Mỗi package dùng tên file cố định cho định nghĩa:

| File | Chỉ chứa | Cấm |
|---|---|---|
| `types.go` | `struct` DTO (dữ liệu thuần, tag json) | hàm, method |
| `enums.go` | kiểu enum + `const` (`iota`) | hàm, method |
| `ports.go` | `interface` | hàm, method, struct |
| `errors.go` | biến lỗi sentinel (`var ErrX = errors.New(...)`) | hàm |
| `*_string.go` | method `String()` của enum, sinh bằng `stringer` | sửa tay |
| file còn lại | hàm + method | **mọi khai báo `type`** |

Quy ước thêm:

- DTO dùng chung nhiều package → `internal/model/`. DTO chỉ dùng nội bộ một package → `types.go` của package đó.
- Interface đặt ở **package dùng nó** (chuẩn Go), trong `ports.go`. Vd `agent/ports.go` chứa `Provider`, `Tool`.
- Chỉ tạo interface khi có ≥ 2 bản cài đặt hoặc cần giả lập khi test.
- Nếu một file định nghĩa vượt giới hạn dòng → tách theo chủ đề: `types_message.go`, `types_usage.go`.
- File `_test.go` được phép khai báo type cục bộ cho test.

## 6. Giới hạn kích thước (ép bằng công cụ)

| Đo | Mềm | Cứng (CI fail) |
|---|---|---|
| Dòng / file | 150 | 250 |
| Dòng / hàm | 30 | 50 |
| Độ rộng dòng | 100 | 120 |
| Độ sâu lồng | 2 | 3 |
| Tham số / hàm | 3 | 4 (hơn → gom vào struct) |
| Cognitive complexity | 10 | 15 |

Công cụ:

- `golangci-lint` với `revive` (`file-length-limit`, `function-length`, `argument-limit`),
  `lll`, `nestif`, `gocognit`, `staticcheck`, `errcheck`, `gofumpt`.
- `tools/archcheck`: chương trình Go nhỏ dùng `go/ast`, kiểm luật mục 5
  (type chỉ được khai báo trong `types.go`/`enums.go`/`ports.go`/`errors.go`/`_test.go`;
  các file đó không chứa hàm). Chạy trong `make check`.

## 7. Phong cách code

**Gọn:**

- Return sớm, không `else` sau `return`.
- Tên ngắn, không lặp tên package: `llm.Client`, không `llm.LLMClient`.
- Không getter/setter; field export khi cần.
- Comment chỉ giải thích *tại sao*, không giải thích *cái gì*.
- Không DI framework; nối tay trong `main.go`.
- Struct dùng được ở zero value khi có thể.

**Lỗi:**

- Bọc lỗi một lần, có ngữ cảnh: `fmt.Errorf("llm send: %w", err)`.
- Không `panic` ngoài `main`. So lỗi bằng `errors.Is/As` với sentinel trong `errors.go`.

**Hiệu năng & tài nguyên:**

- Chỉ thư viện chuẩn: `net/http`, `encoding/json`, `bufio`, `os/exec`, `flag`. Thêm phụ thuộc ngoài phải có lý do ghi rõ.
- Không `init()` làm việc nặng; config đọc lười khi cần.
- Stream SSE bằng `bufio.Scanner`, in ngay từng đoạn; không gom cả response.
- Một `http.Client` dùng chung (giữ kết nối).
- `context.Context` xuyên suốt để Ctrl+C hủy ngay request/lệnh shell.
- Cấp phát trước slice khi biết cỡ; `strings.Builder` cho nối chuỗi.
- Không reflection ngoài `encoding/json`; không goroutine cho mỗi token.
- Build: `CGO_ENABLED=0 go build -trimpath -ldflags "-s -w"` → một binary tĩnh.

**Test:**

- Table-driven, đặt cạnh code (`x_test.go`).
- Lõi thuần test không cần mạng; `llm` test bằng `httptest.Server`.

## 8. Quyết định do Claude đặt (người dùng kiểm lại)

- Tên module/binary: `clicoder` (tránh `cc` vì trùng trình biên dịch C).
- Con số giới hạn ở mục 6.
- Tên file cố định ở mục 5 (`types.go`, `enums.go`, `ports.go`, `errors.go`).
- Package `internal/model` cho DTO dùng chung.
- Dùng `stringer` sinh `String()` cho enum để `enums.go` không chứa hàm.
- Bộ công cụ lint ở mục 6; `tools/archcheck` tự viết.

## 9. Cấu hình agent (`.claude/`)

Luật cho agent nằm ở `.claude/rules/` — **nguồn duy nhất**; tài liệu này chỉ giải thích lý do.
Viết tiếng Anh để tiết kiệm token (nạp mỗi phiên).

```
CLAUDE.md                 tổng quan, lệnh, cây thư mục, luật cứng (< 80 dòng)
CLAUDE.local.md           ghi chú cá nhân (gitignore)
.claude/settings.json     cho phép go build/test/vet/lint; cấm đọc .env
.claude/rules/            architecture (luôn nạp); file-layout, size-limits, go-style (**/*.go);
                          testing (**/*_test.go) — chỉ nạp khi chạm file khớp
.claude/agents/arch-reviewer.md   soát luật, chỉ đọc, model sonnet
.claude/skills/new-package, new-tool
```

Hook `PostToolUse` (`Edit|Write` → `go run ./tools/archcheck --hook`, exit 2 khi sai luật)
**chưa đăng ký**: thêm vào `settings.json` khi `tools/archcheck` đã viết xong.

## 10. Để lại cho người build / vòng sau

- Tính năng cụ thể: provider AI nào, bộ tool, REPL hay TUI, định dạng config.
- Chiến lược token chi tiết (prompt hệ thống, `max_tokens`, cache, compaction).
- Thư mục chưa là git repo; `git init` khi bắt đầu dựng code.
