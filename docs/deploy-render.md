# Hướng dẫn Triển khai TBSG Monitoring Livestock lên Render + GitHub Keep-Alive

Hệ thống chạy bằng **1 Docker Web Service trên Render** (tự động đồng bộ dữ liệu thật từ `monitoring.livestock.datamars.com` mỗi 3 phút về RAM + **Supabase**) kết hợp **GitHub Actions Cron** ping `/api/v1/healthz` mỗi 10 phút để giữ dịch vụ luôn thức (tránh ngủ đông sau 15 phút không có truy cập trên gói Free).

---

## Bước 1 — Push mã nguồn mới lên GitHub (`main`)
- Đảm bảo toàn bộ thay đổi đã được commit và push lên `https://github.com/Phuc0901-pp/Monitoring-Livestock` (nhánh `main`).
- Không commit file `.env` (file `.gitignore` đã loại trừ sẵn).

## Bước 2 — Tạo dịch vụ Web trên Render (Blueprint)
1. Đăng nhập https://dashboard.render.com/ (bằng tài khoản GitHub).
2. Chọn **New +** → **Blueprint** → chọn repo `Phuc0901-pp/Monitoring-Livestock`.
3. Render sẽ tự đọc file `render.yaml` (Docker, region **Singapore**, healthcheck `/api/v1/healthz`, `AUTH_MODE=enforced`).
4. Ở bước nhập **Environment Variables** (`sync: false`), sao chép đúng giá trị từ file `.env` local của bạn vào 12 biến sau:
   - `JWT_SECRET`
   - `ADMIN_EMAIL`
   - `ADMIN_PASSWORD`
   - `DATAMARS_EMAIL`
   - `DATAMARS_PASSWORD`
   - `SUPABASE_URL`
   - `SUPABASE_PUBLISHABLE_KEY`
   - `SUPABASE_SECRET_KEY`
   - `SUPABASE_JWKS_URL`
   - `SMTP_USER`
   - `SMTP_APP_PASSWORD`
   - `ALERT_EMAIL_TO`
5. Bấm **Apply** và chờ Render build Docker (~1–2 phút). Khi **Live**, kiểm tra **Logs** trên Render sẽ thấy:
   - `supabase_initialized ... schema_ready:true`
   - `datamars_connector_enabled ... interval_sec:180`
   - Sau ~1–2 phút: `datamars_sync_completed` (`farms:12`, `animals:4207`, `tags:595`...).

> **Lưu ý gói Render Free:** Nếu dùng `AUTH_MODE=enforced`, đăng nhập tại `https://<ten-app>.onrender.com/login` bằng `ADMIN_EMAIL` / `ADMIN_PASSWORD`. Render tự gán biến `PORT` (`10000`) và cấp sẵn `HTTPS` (`X-Forwarded-Proto: https`).

## Bước 3 — Cấu hình GitHub Actions giữ dịch vụ sống (Keep-Alive)
1. Copy URL Render vừa deploy (ví dụ `https://tbsg-monitoring-livestock.onrender.com`, không có dấu `/` cuối).
2. Vào repo GitHub → **Settings** → **Secrets and variables** → **Actions** → tab **Variables** → **New repository variable**:
   - **Name**: `RENDER_SERVICE_URL`
   - **Value**: `https://tbsg-monitoring-livestock.onrender.com`
3. Vào tab **Actions** trên GitHub → chọn workflow **Keep-Alive Render** → bấm **Run workflow** để test ngay:
   - Nếu trả về `HTTP Status: 200` và JSON `{"status":"ok",...}`, từ đó trở đi GitHub Actions sẽ tự ping mỗi 10 phút (`*/10 * * * *`).

## Lưu ý về giới hạn GitHub & Render Free
- GitHub Actions miễn phí cho public repo là không giới hạn phút chạy; với private repo là **2,000 phút/tháng** (~4,380 lần chạy/tháng × ~10 giây/lần ≈ ~730 phút/tháng — vẫn dư trong hạn mức 2,000 phút).
- Trên gói Render Free, container có thể tự khởi động lại định kỳ hàng ngày hoặc khi deploy mới — toàn bộ dữ liệu đàn bò, thiết bị, cảnh báo và audit log đã lưu trên **Supabase** và sẽ được worker kéo lại từ Datamars Cloud ngay khi container khởi động.
