# Thiết kế: Harness, tự cải thiện, tiết kiệm token — cliCoder

Ngày: 2026-12-19 · Trạng thái: đã duyệt (2026-12-19)
Bổ sung cho: `2026-12-19-architecture-style-design.md` (kiến trúc A + phong cách code, đã duyệt).

## 1. Mục đích

Biến clicoder thành một **harness**: hệ thống quanh model (prompt, guardrails, memory,
hướng dẫn tool, subagent, skill, hook) mà người dùng sửa được và **tự cải thiện theo thời gian**,
đồng thời **giảm token** và **tăng cache hit prompt**.

Nguồn ý tưởng (chỉ lấy phần thực dụng):

| Repo | Lấy | Bỏ |
|---|---|---|
| deepseek-ai/deepseek-harness (MIT) | nhật ký phiên append-only là nguồn sự thật; sự kiện để chen vào vòng lặp | "mọi thứ là plugin", registry dịch vụ, profile/bundle, Web UI |
| google-research/harness2 (Apache-2.0) | harness = dữ liệu sửa được; vòng Propose–Probe–Compose; bài học tích lũy | chạy benchmark, recursion song song lớn, executor ngoài |
| DietrichGebert/ponytail (MIT) | "thang" tối giản code trong system prompt; câu trả lời kết bằng phần bỏ qua/rủi ro; band chi phí | board dashboard, lệnh review/audit/task-to-pr |

## 2. Mục tiêu / Không làm / Cấm

- **Mục tiêu:** harness là file sửa được; mọi thứ model thấy đều ghi log; `evolve` cải thiện
  harness từ log; cache hit cao; hiện chi phí sau mỗi lượt.
- **Không làm:** nạp plugin động (`plugin` của Go không chạy Windows); Web UI; dashboard;
  chạy benchmark hàng loạt; evolve tự động chạy nền.
- **Cấm:** evolve tốn token mà người dùng không gọi; sửa tin nhắn cũ trong lịch sử (phá cache);
  probe chạy trên thư mục thật của người dùng; tự áp harness mới mà không hỏi.

## 3. Các cách đã cân nhắc

| Cách | Đánh đổi | Kết quả |
|---|---|---|
| **1. Lõi nhỏ + hook sự kiện + harness là dữ liệu** | +3 package, vẫn gọn; đạt đủ mục tiêu | **Người dùng chọn** |
| 2. Mọi thứ là plugin kiểu dsh | Linh hoạt nhất; plugin phải là tiến trình riêng trên Windows → khởi động chậm, nhiều tầng | Loại |
| 3. Chỉ prompt Ponytail + cache | Rẻ nhất; không tự cải thiện, không hook | Loại |

## 4. Thay đổi kiến trúc

Thêm package (theo luật tách file đã duyệt):

```
internal/session/   nhật ký JSONL append-only; Derive(events) -> messages (hàm thuần)
internal/hook/      bus sự kiện + chạy hook ngoài qua stdio
internal/harness/   nạp harness theo tầng, dựng prompt theo thứ tự cố định
internal/evolve/    lệnh evolve: reflect -> probe -> compare -> adopt
```

Chiều phụ thuộc mới:

```
cmd -> evolve -> agent -> {llm, tool, budget, ui, config, session, hook, harness} -> model
```

`evolve` nằm trên `agent` vì nó chạy agent để probe. Các package cùng tầng không import nhau.

## 5. Harness là dữ liệu

### 5.1 Vị trí và tầng

Ba tầng, tầng trên ghi đè tầng dưới theo từng file:

1. Mặc định nhúng trong binary (`embed`).
2. Toàn cục: `~/.clicoder/harness/`.
3. Dự án: `.clicoder/harness/`.

### 5.2 Cấu trúc

```
harness/
  harness.json        version, model mặc định, tool bật, giới hạn token, thứ tự section
  system.md           vai trò + thang Ponytail + quy tắc trả lời ngắn
  guardrails.md       điều cấm (xóa file ngoài dự án, lộ secret, ...)
  tools.md            hướng dẫn dùng tool (khi nào grep, khi nào đọc theo dải dòng)
  lessons.md          bài học do evolve ghi (giới hạn 60 dòng)
  skills/<name>.md    skill: chỉ tên + 1 dòng mô tả vào prompt; nội dung nạp khi gọi tool `skill`
  profiles/<name>.json  profile subagent: tool được phép, section prompt thêm, model, ngân sách
  history/<hash>/     ảnh chụp harness đã áp dụng (evolve ghi)
```

Config dùng JSON (thư viện chuẩn), prompt dùng Markdown.

### 5.3 Harness hash

Mỗi lần nạp tính SHA-256 trên nội dung đã ghép. Ghi vào log phiên để evolve biết phiên
nào chạy harness nào.

## 6. Nhật ký phiên (từ dsh)

- File: `.clicoder/sessions/<id>.jsonl`, mỗi dòng một sự kiện, chỉ ghi thêm.
- Sự kiện: `session/start` (model, harness hash, cwd), `user/message`, `request/meta`
  (prefix hash, tools hash, series), `assistant/message` (nội dung, usage gồm cache read/write),
  `tool/call`, `tool/result` (đã cắt? kích thước gốc), `compaction` (tóm tắt),
  `turn/end` (trạng thái, test qua/rớt nếu biết), `subagent/link` (id phiên con).
- **Luật:** thứ gì model thấy phải đọc lại được từ log. `session.Derive` là hàm thuần dựng
  lịch sử gửi model từ sự kiện. Resume = đọc log + Derive.
- Ghi: buffer, flush ở cuối mỗi step và khi thoát/Ctrl+C.

## 7. Hook sự kiện (từ dsh, rút gọn)

Sự kiện cố định: `pre-step`, `pre-request`, `pre-tool`, `post-tool`, `turn-end`.

- **Plugin trong binary:** hàm Go đăng ký trong `cmd/clicoder/main.go`. Nhận payload,
  được sửa payload, trả quyết định `Continue` hoặc `Block{Reason}`. Chạy theo thứ tự đăng ký.
- **Hook ngoài:** `.clicoder/hooks.json`: `{event, match, command, timeout}`. Gửi JSON qua stdin.
  Exit 0 = tiếp tục; exit 2 = chặn, stderr gửi cho model; mã khác = lỗi, báo người dùng,
  tiếp tục. Timeout mặc định 10s. Cùng quy ước với hook Claude Code để dễ học.
- Hook không được sửa tin nhắn đã ghi log (giữ cache, giữ luật mục 6).

## 8. Cache hit prompt

Thứ tự request cố định, phần ít đổi đặt trước:

1. Định nghĩa tool: sắp theo tên, JSON tất định.
2. `system.md` + `guardrails.md` + `tools.md` → **điểm cache 1**.
3. `lessons.md` + danh mục skill → **điểm cache 2**.
4. Lịch sử chỉ ghi thêm → **điểm cache cuối** ở tin nhắn mới nhất.
5. Thông tin hay đổi (giờ, cwd, git branch) nằm trong khối `<env>` của tin nhắn user mới nhất,
   không bao giờ trong system.

Luật:

- Không sửa tin nhắn cũ. Output tool cắt **lúc tạo**, không cắt lại sau.
- Đổi harness hoặc compaction → bắt đầu "series" mới, ghi `request/meta`.
- `request/meta` ghi prefix hash; prefix đổi ngoài dự kiến → cảnh báo trong band.
- Provider có cache tường minh (đặt điểm cache) dùng các điểm trên; provider cache tự động theo
  tiền tố hưởng lợi từ thứ tự cố định.

## 9. Giảm token

**Output (từ Ponytail):** `system.md` mặc định gồm:

- Thang trước khi viết code: cần tồn tại không → có sẵn trong code chưa → thư viện chuẩn →
  tính năng nền tảng → dependency đã cài → một dòng được không → chỉ khi đó mới viết tối thiểu,
  kèm một test nhỏ nếu có logic.
- Không cắt: kiểm tra đầu vào ở biên tin cậy, xử lý mất dữ liệu, bảo mật.
- Trả lời ngắn, không mào đầu/tóm tắt; kết bằng một dòng `Skipped/Risks:` nếu có.
- Sửa file bằng `edit` (thay chuỗi), không viết lại cả file.

Nếu chép nguyên văn câu chữ Ponytail → thêm file `NOTICE` ghi MIT của Ponytail.

**Input (`budget`):**

- Output tool cắt đầu+đuôi (mặc định 200 dòng / 16KB) kèm dòng
  `[cắt N dòng; dùng grep hoặc read với dải dòng]`.
- Mô tả tool ≤ 25 từ; schema tối thiểu.
- Compaction khi lịch sử vượt 70% cửa sổ ngữ cảnh: tóm tắt phần cũ, series mới.
- Độ dài/chi phí mỗi lượt: điều khiển bằng prompt + `effort` + `task_budget`, không hạ
  `max_tokens` (xem mục 12c).

## 10. Subagent

- Tool `task(profile, prompt)` chạy agent con trong cùng tiến trình (goroutine), dùng cùng harness
  + profile riêng trong `profiles/`.
- Phiên con có log riêng, phiên cha ghi `subagent/link`.
- Phiên cha chỉ nhận **kết quả cuối** của con (tiết kiệm ngữ cảnh cha).
- Ngân sách token của con trừ vào ngân sách lượt của cha.

## 11. Band (từ Ponytail)

Một dòng sau mỗi lượt:

```
$0.012 · in 12.3k (cache 89%) · out 420 · 3 tool · test ✓ · harness a1b2c3
```

- Cache % = cache read / tổng input.
- Test ✓/✗: lấy từ lần cuối tool `bash` chạy lệnh test (mẫu lệnh test khai báo trong `harness.json`).
- `--quiet` tắt band.

## 12. Tự cải thiện: `clicoder evolve` (từ Harness², rút gọn)

Chỉ chạy khi người dùng gọi. Mỗi lần có trần token (mặc định 200k, `--budget`).

```
clicoder evolve [--session <id> | --last N] [--k 2] [--budget 200k] [--yes]
```

1. **Reflect:** đọc log phiên → số liệu tất định (token, chi phí, số lượt, lỗi tool,
   test, lần người dùng sửa lại) → LLM đề xuất ≤ k bản sửa harness (dạng diff trên file
   harness), mỗi bản kèm lý do.
2. **Probe:** với mỗi ứng viên, chạy lại task đầu tiên của phiên **không tương tác** trong
   bản sao cô lập (`git worktree` nếu là repo git, nếu không thì copy vào thư mục tạm),
   ngân sách chia đều.
3. **Compare:** điểm tất định — test không được tệ hơn gốc; sau đó ít token/chi phí hơn,
   ít lượt hơn. Gốc lấy từ log phiên (không chạy lại).
4. **Adopt:** in bảng so sánh; người dùng xác nhận (trừ `--yes`) → ghi harness mới, chụp vào
   `history/<hash>/`, thêm bài học vào `lessons.md` (bỏ trùng, giữ ≤ 60 dòng, bỏ dòng cũ nhất).
5. `clicoder evolve --rollback <hash>` quay về harness cũ.

Probe chạy cùng guardrails và hook; tool `bash` chỉ chạy trong thư mục cô lập.

## 12a. Bổ sung sau soát (quyết định do Claude đặt)

- **Trạng thái code cho probe:** `evolve` yêu cầu thư mục là git repo. `session/start` ghi
  `git HEAD` + bản vá thay đổi chưa commit (≤ 1MB; lớn hơn → phiên đánh dấu không replay được).
  Probe tạo worktree tại HEAD đó, áp bản vá, rồi chạy task.
- **So sánh:** theo **lượt đầu tiên** cả hai phía. Mỗi `turn/end` ghi số liệu riêng của lượt,
  nên gốc = số liệu lượt 1 trong log, không phải cả phiên.
- **Shell:** tool tên `shell` (không gọi `bash`). Windows dùng `pwsh` nếu có, không thì
  `powershell.exe -NoProfile -Command`; Linux/macOS dùng `sh -c`. Hook ngoài chạy qua cùng shell.
  Mẫu lệnh test trong `harness.json` so khớp trên chuỗi lệnh gốc.
- **Ràng buộc trong code (không chỉ prompt):** tool đọc/sửa file từ chối đường dẫn ngoài thư mục
  gốc dự án (hoặc worktree khi probe). Shell chạy với cwd cố định + danh sách cấm cấu hình được;
  **giới hạn thật:** Windows không có sandbox OS, shell vẫn có thể ghi ra ngoài — ghi rõ trong
  tài liệu người dùng.
- **Evolve ghi vào tầng nào:** tầng dự án `.clicoder/harness/` + `.clicoder/harness/history/`.
  Tầng toàn cục chỉ khi `--global`.
- **Giá và cửa sổ ngữ cảnh:** bảng nhúng trong binary theo model, ghi đè được trong `config`.
- **Thứ tự build:** agent cơ bản (`llm`, `tool`, `agent`, `ui`, `session`, `budget`) trước;
  `harness` tầng + cache; rồi `hook`, subagent; `evolve` cuối.

## 12b. Người dùng quyết định (2026-12-19)

- **Provider v1: Anthropic.** Provider khác thêm sau qua interface `Provider`.
- **Duyệt thao tác:** sửa file trong dự án làm luôn; lệnh `shell` hỏi trước, trừ lệnh khớp
  danh sách cho phép trong `harness.json` (vd `go test *`). `--yes` = tự động hoàn toàn.
  Hỏi/duyệt đi qua sự kiện `pre-tool`; `ui` hiện câu hỏi.

## 12c. Chi tiết Anthropic (đối chiếu skill claude-api, 2026-12-19)

- **Đổi luật "chỉ thư viện chuẩn" (cần người dùng đồng ý):** dùng SDK chính thức
  `github.com/anthropics/anthropic-sdk-go/v2` cho package `llm`. Lý do: API thay đổi nhanh
  (thinking, refusal fallback, preserved thinking, cache, stream tool input); SDK lo stream SSE,
  retry, kiểu dữ liệu, xác thực (`ant auth login` hoặc `ANTHROPIC_API_KEY`). Binary to hơn vài MB,
  khởi động gần như không đổi. Vẫn là phụ thuộc ngoài duy nhất.
- **Model mặc định:** `claude-opus-5-5` (1M context, $4/$20 per MTok, cache read $0.20).
  Thinking `adaptive` (không tắt được trên model này). Đặt `effort` rõ ràng: `medium` cho lượt
  chính, `low` cho subagent/việc đơn giản. Model và effort ghi trong `harness.json` / profile.
- **Effort cố định trong một phiên:** đổi `effort` ở cấp request giữa phiên làm mất cache phần
  messages. Muốn đổi giữa phiên thì dùng tin nhắn system đổi effort (beta), không đổi tham số.
- **`max_tokens` không đặt thấp:** đặt thấp sẽ cắt câu trả lời giữa chừng và phải chạy lại.
  Stream với `max_tokens` ~64000. Độ dài câu trả lời điều khiển bằng prompt (Ponytail) + `effort`.
  Ngân sách cả vòng lặp dùng `task_budget` (beta `task-budgets-2026-03-13`, tối thiểu 20k).
  **Thay thế** dòng "`max_tokens` theo loại lượt" ở mục 9.
- **Cache (bổ sung mục 8):** tối đa 4 điểm cache. Cách bền cho agent: 1 điểm tường minh ở cuối
  phần tĩnh (tools + system) + cache tự động cấp request cho phần đuôi hội thoại. Tiền tố tối thiểu
  để được cache là 512 token trên model mới. TTL 5 phút mặc định (các lượt cách nhau < 5 phút).
  Kiểm tra bằng `usage.cache_read_input_tokens` / `cache_creation_input_tokens`.
- **Thông tin hay đổi (giờ, cwd, git branch):** gửi bằng tin nhắn `role: "system"` thêm vào cuối
  `messages` (Opus 5.5, Sonnet 5.5, Haiku 5.5 hỗ trợ), không sửa `system` đầu → giữ cache.
- **Log giữ nguyên block:** lưu nguyên mọi content block của assistant, kể cả block `thinking`,
  và gửi lại y nguyên. API kiểm tra lịch sử không bị sửa (preserved thinking); sửa có thể bị 400.
- **Compaction = hội thoại mới từ bản tóm tắt** (không sửa lịch sử cũ), ghi sự kiện `compaction`.
- **Refusal:** luôn kiểm tra `stop_reason` trước khi đọc nội dung. Bật fallback phía server
  `fallbacks: "default"` + beta `server-side-fallback-2026-07-01`.
- **Tool:** `strict: true`; stream thì bật `eager_input_streaming: true` và tự kiểm tra input theo
  schema trước khi chạy. Không dùng `tool_choice` ép buộc (`any`/`tool` trả 400). Nhiều tool cùng
  lượt: chạy song song, trả mọi `tool_result` trong **một** tin nhắn user; tool lỗi trả `is_error: true`.
- **Bảng giá/cửa sổ ngữ cảnh** nhúng trong binary từ bảng model hiện hành; ghi đè trong config.

## 13. Quyết định do Claude đặt

- Ba tầng harness; JSON + Markdown; vị trí `.clicoder/`.
- 5 sự kiện hook; quy ước exit code giống Claude Code.
- Ngưỡng: cắt 200 dòng/16KB, compaction 70%, lessons 60 dòng, evolve 200k token, k=2.
- Evolve chấm điểm tất định, không dùng LLM làm giám khảo.
- Subagent chạy trong tiến trình, không song song mặc định.

- Subagent mặc định cùng model chính (`claude-opus-5-5`) ở `effort: low`; đổi sang model rẻ hơn
  (vd `claude-haiku-5-5`) là lựa chọn của người dùng, sửa trong `profiles/`.

## 14. Để lại cho người build / vòng sau

- Tên lệnh con khác ngoài `evolve` (vd `resume`, `fork`).
- Định dạng chính xác của từng sự kiện JSON (theo mục 6).
