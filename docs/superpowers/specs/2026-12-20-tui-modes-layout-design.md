# TUI: mở mặc định, 4 chế độ quyền, layout màn chào

Ngày 2026-12-20. Bổ sung cho `2026-12-20-tui-design.md` (§5.1, §6.3, §8, §9.2); chỗ nào khác thì tài liệu này
thắng.

## Mục đích

Người dùng thử TUI phase 2 và muốn:

1. Gõ `clicoder` là mở TUI (AI nối ở phase 3).
2. Giới hạn việc AI tự ý thực thi: 4 chế độ quyền như Claude Code, Shift+Tab xoay vòng — hoặc hỏi trước,
   hoặc tự làm.
3. Màn chào căn đúng lưới ô và co giãn theo kích thước terminal (yêu cầu layout chi tiết của người dùng).

## Các cách đã cân nhắc (người dùng chọn A)

- **A. Gộp agent Plan vào chế độ Plan.** Shift+Tab xoay `ask → auto-edit → plan`; `bypass` chỉ có khi mở bằng
  `--yes`. Agent chỉ còn Build. Giống Claude nhất, không có hai chữ "Plan".
- B. Giữ cả agent Build/Plan (Tab) và 4 chế độ (Shift+Tab): hai "Plan" khác nghĩa, khó hiểu khi kết hợp.
- C. Giữ agent Build/Plan, Shift+Tab chỉ xoay `ask / auto-edit / bypass`: không đúng "4 chế độ như Claude".

## 1. Mở mặc định

- `clicoder` mở TUI khi stdin và stdout đều là terminal, không có `resume`/`fork`/`--resume`/`--trust-hooks`.
- Ngược lại chạy REPL dòng như cũ. `--repl` ép REPL. `--tui` vẫn nhận: ép TUI (lỗi nếu xung đột như cũ).
- `--yes` truyền vào TUI: bật `bypass` trong vòng xoay và mở ở `bypass`.

## 2. Chế độ quyền

| Chế độ | `edit` | `shell` | Khác |
|---|---|---|---|
| `ask` (mặc định TUI) | hỏi | hỏi (trừ lệnh khớp `allow`) | chạy |
| `auto-edit` | chạy | hỏi (trừ `allow`) | chạy |
| `plan` | từ chối: `Plan mode is read-only; ask the user to switch modes (shift+tab)` | luôn hỏi (bỏ qua `allow`, `--yes`) | chạy |
| `bypass` | chạy | chạy | chạy |

- `deny` luôn chặn trước, mọi chế độ.
- Enum dùng chung `model.PermMode` (TUI không import `agent`). Giá trị 0 là `auto-edit` = hành vi hiện nay
  của REPL và probe của `evolve`, nên các nơi tạo `agent.Config` cũ không đổi hành vi. REPL: `--yes` như cũ.
- `agent.Decide` áp dụng bảng trên ngay bây giờ (thuần, có test). TUI đặt `Mode` cho từng lượt ở phase 3;
  chế độ đổi giữa phiên chỉ áp dụng từ lượt kế tiếp. Subagent (`task`) kế thừa chế độ của cha.
- TUI: Shift+Tab xoay chế độ (popup `@` mở: vẫn là hoàn tất đường dẫn). Tab ngoài popup không làm gì.
  `/agents` vẫn còn (chỉ có Build; chỗ cho agent tự viết sau này).
- Hiện: nhãn chế độ căn phải trên dòng model trong ô nhập (`ask` xám, `auto-edit` tím, `plan` cam,
  `bypass` đỏ). Thanh `┃` và chữ `Build` lấy màu chế độ khi là `plan`/`bypass`, còn lại xanh dương.
  Gợi ý dưới ô: `shift+tab mode   ctrl+p commands`. `/help` ghi rõ 4 chế độ.

## 3. Layout màn chào

Một hàm `homeLayout(cols, rows, textRows)` trả mọi toạ độ; `welcome` chỉ đọc kết quả. Làm tròn xuống ở mọi chỗ.

- `W = clamp(cols-4, 30, 76)`; `cols < 36`: `W = cols-2`. `left = (cols-W)/2`.
- Logo: khối 3 dòng khi `cols ≥ 50` và `logoW+4 ≤ cols`; chữ 1 dòng `CLICODER` (CLI xám, CODER trắng) khi
  `36 ≤ cols < 50`; không có khi `cols < 36` hoặc `rows < 14`. Logo căn giữa màn hình: `x = (cols-logoW)/2`
  *(Claude quyết: công thức `left + (W-logoW)/2` của yêu cầu lệch tới 2 cột ở 167 cột, trái tiêu chí ≤ 1)*.
- Từ trên xuống: logo, 1 dòng trống, khung (rộng đúng W), 1 dòng trống, dòng thông báo/gợi ý.
- Khung: `┃` cột 0, chữ từ cột 2, chừa phải 1 cột (rộng chữ `W-3`); padding trên/dưới 1 dòng; ô nhập 1–6 dòng
  rồi cuộn trong; 1 dòng trống; dòng model.
- `rows < 20`: bỏ padding khung và các dòng trống. Không đủ chỗ: bỏ logo, rồi giảm số dòng ô nhập; không bao
  giờ tràn qua dòng cuối (thư mục + version).
- `top = (rows - blockH)/2`, nhưng không quá `rows-1-blockH`.
- Thông báo: bắt đầu `left+2`, xám, cắt `…` ở `W-2`, ẩn sau 3 giây; luôn giữ chỗ 1 dòng. Gợi ý phím và
  `ctrl+c again to exit` căn phải tại `left+W`.
- Placeholder đầy đủ khi vừa, không thì `Ask anything...`. Dòng model: `Build` không bao giờ bị cắt, nhãn chế
  độ không bao giờ bị bỏ; thiếu chỗ thì bỏ provider trước, rồi cắt model bằng `…`.
- Ô nhập tối đa 6 dòng ở cả màn hội thoại *(Claude quyết: một giới hạn cho cả hai màn)*.
- Đổi kích thước: gom các sự kiện resize, vẽ lại sau 30 ms yên.
- Test: snapshot chuỗi cho 167×26, 120×30, 80×24, 60×20, 40×15, 30×10, kiểm các tiêu chí của người dùng
  (lề trái/phải chênh ≤ 1, thẳng cột W, 1 dòng trống trước thông báo khi đủ chỗ, không tràn, ẩn thông báo
  không dịch chuyển gì).

## Không làm

- Ghi nhớ chế độ giữa các lần mở; cờ `--permission-mode`; phím đổi agent (chỉ có Build).
- Nối chế độ vào lượt AI trong TUI (phase 3).
