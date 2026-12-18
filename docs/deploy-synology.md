# Hướng dẫn Triển khai Datamars Livestock Monitor trên NAS Synology

Tài liệu này hướng dẫn triển khai phiên bản thương mại trên **Synology NAS** (Container Manager / Docker) kèm **cảnh báo Gmail SMTP (TLS 1.3)** và **lưu trữ Audit Log bền vững** theo chuẩn Nghị định 53/2022/NĐ-CP & VietGAHP.

---

## 1. Chuẩn bị Thư mục trên NAS Synology

1. Mở **File Station** trên DSM → tạo thư mục:
   - `/volume1/docker/datamars`
   - `/volume1/docker/datamars/data`
   - `/volume1/docker/datamars/backups`
2. Chép toàn bộ mã nguồn dự án vào `/volume1/docker/datamars`.

---

## 2. Cấu hình Biến môi trường (`.env`)

Sao chép `.env.example` thành `.env` tại `/volume1/docker/datamars/.env`:

```env
PORT=8080
DATA_DIR=/data
DOMAIN_NAME=livestock.your-domain.vn

AUTH_MODE=enforced
JWT_SECRET=<chuỗi-ngẫu-nhiên-tối-thiểu-32-ký-tự>
ADMIN_EMAIL=<email-quản-trị-của-bạn>
ADMIN_PASSWORD=<mật-khẩu-đăng-nhập-dashboard>

SMTP_HOST=smtp.gmail.com
SMTP_PORT=587
SMTP_USER=<gmail-gửi-cảnh-báo>
SMTP_APP_PASSWORD=<mã-ứng-dụng-16-ký-tự-gmail>
ALERT_EMAIL_TO=<gmail-nhận-cảnh-báo>
```

> **Lưu ý bảo mật:** File `.env` chỉ lưu trực tiếp trên NAS (không đưa vào Git). `SMTP_APP_PASSWORD` hỗ trợ có hoặc không có khoảng trắng (hệ thống tự chuẩn hóa).

---

## 3. Khởi chạy bằng Container Manager / Docker Compose

Kết nối SSH vào NAS Synology và chạy:

```bash
cd /volume1/docker/datamars
docker compose -f docker-compose.synology.yml up -d --build
```

- Truy cập Web UI qua HTTPS: `https://<IP-NAS>:8443` (hoặc tên miền `https://<DOMAIN_NAME>:8443`).
- Kiểm tra Health Check: `GET /api/v1/healthz`.
- Kiểm tra Prometheus metrics: `GET /metrics`.

---

## 4. Kiểm tra gửi Email Cảnh báo & Xuất sổ VietGAHP

1. Vào tab **Hệ thống & Audit** → nhấn **Gửi Email Cảnh báo Thử** để xác nhận kết nối Gmail SMTP STARTTLS thành công.
2. Mọi cảnh báo mới mức **P0** (`GATEWAY_DOWN`) hoặc **P1** (bò nghi chấn thương khi phân loại thú y) sẽ tự động gửi email (chống gửi trùng trong 6 giờ).
3. Vào tab **Sức khỏe & Chấn thương** → nhấn **Xuất Sổ VietGAHP (CSV)** để tải file chuẩn UTF-8 BOM mở trực tiếp trên Excel.

---

## 5. Lập lịch Sao lưu Tự động (Control Panel → Task Scheduler)

Tạo **Scheduled Task → User-defined script** chạy hằng ngày lúc `02:00`:

```bash
sh /volume1/docker/datamars/scripts/backup_synology.sh
```

Script tự động nén `/volume1/docker/datamars/data` (gồm `audit/audit.jsonl`) và giữ 30 ngày gần nhất; có thể kết hợp **Hyper Backup** để đẩy bản sao lưu off-site.
