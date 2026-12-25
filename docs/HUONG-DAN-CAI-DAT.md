# Hướng dẫn cài đặt và vận hành

Dùng cho mọi module Flint: Kho, Bán hàng, CRM, Gara. Các ví dụ lấy module `kho`; module khác thì thay tên (`ban-hang`, `crm`, `gara`).

Mỗi module là một gói `flint-<module>-<phiên bản>-linux-amd64.tar.gz`. Trong gói có sẵn chương trình và giao diện, máy chủ không cần cài Go hay Node.

## 1. Cài đặt

Cần Ubuntu 22.04 hoặc Debian 12 trở lên, 1 GB RAM và quyền `sudo`.

```bash
sha256sum --ignore-missing -c SHA256SUMS-<phiên bản>
tar xzf flint-kho-<phiên bản>-linux-amd64.tar.gz
cd flint-kho-<phiên bản>-linux-amd64
sudo ./install.sh --shop "Kho Minh Phát" --domain kho.minhphat.vn
```

Cài xong, màn hình hiện cổng đang dùng và **mã thiết lập**.

| Tùy chọn | Ý nghĩa |
| --- | --- |
| `--shop "<tên>"`, `--color "#0b63ce"` | Tên cửa hàng, màu chính. Sửa lại được trong trang Cấu hình |
| `--domain <tên miền>` | Tạo sẵn cấu hình Caddy và Nginx cho tên miền |
| `--port <cổng>` | Mặc định là cổng trống đầu tiên từ 5240 |
| `--name <tên>` | Tên bản cài. Cần khi cài hai cửa hàng cùng một module trên một máy |
| `--lan` | Cho máy khác trong mạng nội bộ vào thẳng, không qua HTTPS |
| `--sample` | Nạp dữ liệu mẫu để dùng thử. Chỉ gói tạo với `--sample` mới có |

Bộ cài không sửa Caddy, Nginx hay tường lửa. Cửa hàng mới luôn trống, trừ khi chọn `--sample`.

**Nhiều module trên một máy:** giải nén và chạy `install.sh` của từng gói. Mỗi bản có người dùng hệ thống, cổng, dữ liệu, bản sao lưu và đăng nhập riêng.

Các file nằm ở đâu:

| Đường dẫn | Nội dung |
| --- | --- |
| `/var/lib/flint/kho` | Dữ liệu `flint.sqlite`, cấu hình và logo `client/`, bản sao lưu `backups/` |
| `/etc/flint/kho.env` | Cổng và các thiết lập của máy chủ |
| `/opt/flint/kho` | Chương trình. Bản đang dùng và bản trước đó |

## 2. Đăng nhập lần đầu

1. Mở trang, nhập mã thiết lập, đặt tên đăng nhập và mật khẩu của chủ. Mã chỉ dùng được một lần. Xem lại mã: `sudo flint-kho code`.
2. Vào **Tài khoản** để thêm nhân viên và chọn vai trò. Bảng **Quyền theo vai trò** cho biết ai làm được gì.
3. Nhân viên nghỉ việc: mở tài khoản, bỏ chọn đang dùng. Các máy đang đăng nhập bằng tài khoản đó bị đăng xuất ngay.

Chủ quên mật khẩu:

```bash
sudo flint-kho password            # xem danh sách tài khoản
sudo flint-kho password <tên>      # tạo mật khẩu mới
```

## 3. Cấu hình và nhận diện

Tên, màu, logo, đơn vị và hình thức thanh toán đổi ngay trong trang **Cấu hình**. Phần ít đổi hơn nằm trong `/var/lib/flint/kho/client/config.json`: cách gọi (`labels`), tiền tố số phiếu (`numbering`), trường riêng của hàng (`itemFields`).

Biểu tượng khi cài lên điện thoại: đặt `icon-192.png`, `icon-512.png`, `icon-maskable-512.png` vào `/var/lib/flint/kho/client/public/`.

Sửa file xong:

```bash
sudo flint-kho check && sudo flint-kho restart
```

## 4. Tên miền và HTTPS

Trỏ tên miền về máy chủ, rồi chọn một cách.

**Caddy**, tự lo chứng chỉ:

```bash
sudo sh -c 'cat /etc/flint/kho.Caddyfile >> /etc/caddy/Caddyfile'
sudo systemctl reload caddy
```

**Nginx**, dùng thêm certbot:

```bash
sudo cp /etc/flint/kho.nginx.conf /etc/nginx/conf.d/flint-kho.conf
sudo nginx -t && sudo systemctl reload nginx
sudo certbot --nginx -d kho.minhphat.vn
```

Chương trình chỉ nghe trên `127.0.0.1`, nên người ngoài phải đi qua HTTPS. Máy chủ web phải chuyển tiếp `Host` và `X-Forwarded-Proto` như trong file mẫu; thiếu thì cookie đăng nhập không được đánh dấu chỉ dùng qua HTTPS. Đừng dùng `--lan` trên máy có địa chỉ IP công cộng.

## 5. Sao lưu và khôi phục

Máy chủ tự sao lưu lúc khoảng 2 giờ sáng (theo giờ của máy) và giữ 14 bản gần nhất. Mỗi bản gồm dữ liệu, cấu hình và logo. Chủ cũng bấm **Sao lưu ngay** hoặc tải bản sao về máy trong trang **Cấu hình**.

```bash
sudo flint-kho backup              # sao lưu ngay
sudo flint-kho backups             # danh sách
sudo flint-kho verify <file>       # kiểm tra một bản
sudo flint-kho restore <file>      # khôi phục dữ liệu
sudo flint-kho restore --config <file>   # lấy cả cấu hình và logo, dùng khi chuyển sang máy mới
```

Khôi phục tự dừng và chạy lại chương trình. File hỏng, file của module khác hoặc của phiên bản mới hơn bị từ chối, dữ liệu hiện tại giữ nguyên. Trước khi thay, dữ liệu hiện tại được cất thành một bản có đuôi `-truoc-khoi-phuc`. Khôi phục xong mọi người phải đăng nhập lại.

Bản sao lưu chứa toàn bộ dữ liệu khách hàng và **không được mã hóa**. Cất ở nơi chỉ người có trách nhiệm mở được.

**Chép sang máy khác.** Bản sao trên cùng máy không cứu được khi hỏng ổ đĩa. Tạo một chương trình nhận đường dẫn của bản mới, ví dụ `/usr/local/bin/chep-ban-sao`:

```bash
#!/bin/sh
exec rclone copy "$1" kho-du-phong:flint/
```

```bash
sudo chmod 755 /usr/local/bin/chep-ban-sao
```

Bỏ dấu `#` ở dòng `FLINT_BACKUP_HOOK` trong `/etc/flint/kho.env`, chạy `sudo flint-kho restart`, rồi thử bằng `sudo flint-kho backup`. Chương trình này chạy bằng người dùng `flint-kho`, chỉ đọc và ghi được trong `/var/lib/flint/kho`, nên cấu hình của rclone đặt ở `/var/lib/flint/kho/.config/rclone/`.

Mỗi quý nên khôi phục thử một bản lên máy khác để chắc bản sao dùng được.

## 6. Nâng cấp

Giải nén gói mới và chạy `sudo ./install.sh` (thêm `--name` nếu lúc cài có đặt tên riêng).

Bộ cài kiểm tra cấu hình, dừng chương trình, sao lưu, đổi sang bản mới rồi kiểm tra bản mới có chạy không. Nếu không chạy, nó tự đưa chương trình **và dữ liệu** về như trước lúc nâng cấp. Thời gian dừng thường chỉ vài giây.

## 7. Gỡ cài đặt

```bash
sudo flint-kho uninstall           # giữ dữ liệu; cài lại cùng tên thì dùng tiếp
sudo flint-kho uninstall --purge   # xóa cả dữ liệu và bản sao lưu, có hỏi lại
```

## 8. Docker

Dùng khi máy chủ đã chạy sẵn Docker. Trong thư mục của gói:

```bash
SHOP="Kho Minh Phát" PORT=5240 docker compose -f docker/compose.yaml up -d --build
docker compose -f docker/compose.yaml exec app /app/flint code
docker compose -f docker/compose.yaml exec app /app/flint backup
```

Dữ liệu nằm trong volume `flint-kho_data`. Nâng cấp bằng cách chạy lại lệnh `up` trong thư mục của gói mới, nhớ sao lưu và chép bản sao ra ngoài trước. Cách này **không tự quay về bản cũ** khi lỗi.

Khôi phục:

```bash
docker compose -f docker/compose.yaml stop
docker compose -f docker/compose.yaml run --rm app restore /data/backups/<file>
docker compose -f docker/compose.yaml up -d
```

## 9. Dùng module trong dự án của khách

Trong kho mã nguồn (cần Go 1.26 và Node 22):

```bash
FLINT_CONFIG=configs/kho/config.json ./bin/flint new configs/minh-phat --name "Kho Minh Phát" --color "#0f766e"
# sửa configs/minh-phat/config.json, đặt logo và biểu tượng vào configs/minh-phat/public/
# rồi ghi tên file logo vào config.json, phần brand: "logo": "/logo.png"
deploy/release.sh minh-phat        # gói riêng của khách này
deploy/release.sh                  # gói cho tất cả module, ra thư mục release/
deploy/release.sh kho --arch amd64,arm64 --version 1.0.0
deploy/release.sh kho --sample     # kèm dữ liệu mẫu, chỉ để dùng thử
```

Gói của khách mang theo nguyên cấu hình, logo và biểu tượng trong thư mục của khách. Gói của module mẫu thì bỏ dữ liệu mẫu, logo và thông tin công ty mẫu. Nâng cấp không ghi đè cấu hình, logo và biểu tượng đang có trên máy chủ. Module mới chỉ cần có `configs/<tên>/config.json` và `demo.json` là có gói cài đặt, không phải sửa gì trong `deploy/`. Module mới có tài khoản thì khai quyền trong `internal/suite` như các module hiện có.

Nhúng module vào một phần mềm khác: `FLINT_BASE=/kho` đặt trang ở đường dẫn con, `FLINT_FRAME_ANCESTORS` cho phép nhúng trong iframe.

## 10. Khi có sự cố

| Hiện tượng | Cách xử lý |
| --- | --- |
| Không mở được trang | `sudo flint-kho status`, rồi `sudo flint-kho logs` |
| Trang chạy trên máy chủ nhưng tên miền báo 502 | Cổng trong Caddy hoặc Nginx phải trùng `PORT` trong `/etc/flint/kho.env` |
| Báo sai mật khẩu nhiều lần | Đợi hết thời gian hiện trên màn hình, tối đa 15 phút, hoặc đặt mật khẩu mới bằng `flint-kho password` rồi `restart` |
| Mọi người cùng bị chặn đăng nhập | Kiểm tra `FLINT_TRUST_PROXY=1` và máy chủ web có gửi `X-Forwarded-For` |
| Không thấy mã thiết lập | Đã có tài khoản chủ. Dùng `flint-kho password` |
| Sửa cấu hình xong không chạy | `sudo flint-kho check` chỉ ra chỗ sai |
| Khôi phục báo phiên bản mới hơn | Nâng cấp chương trình trước, rồi khôi phục |
| Đổi cổng | Sửa `PORT` trong `/etc/flint/kho.env`, `sudo flint-kho restart`, sửa cả Caddy hoặc Nginx |

Máy chủ thuê thường để giờ UTC, khi đó 2 giờ sáng là 9 giờ sáng Việt Nam. Đổi giờ máy: `sudo timedatectl set-timezone Asia/Ho_Chi_Minh`.

Sao lưu có chạy không: `systemctl list-timers 'flint-*'` và `sudo flint-kho backups`.
