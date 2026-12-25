# Flint Kho

Module quản lý kho dùng cho nhiều khách: **tồn kho nhiều kho, nhập hàng, xuất kho, chuyển kho, kiểm kho, trả hàng nhập, nhà cung cấp và công nợ**.

Backend **Go**, giao diện **TypeScript** (React), chia theo nghiệp vụ (**Domain-Driven Design**), cài được như ứng dụng (**PWA**).

Demo: https://flint-kho.pages.dev

## Chạy

Cần Go 1.26 và Node 22 để build. Máy chủ của khách chỉ cần một file `bin/flint`, giao diện nằm sẵn bên trong.

```bash
make            # build giao diện và máy chủ, ra bin/flint
./bin/flint     # http://127.0.0.1:5240, cấu hình configs/kho
make test       # test Go, kiểm tra kiểu TypeScript
make demo       # bản demo tĩnh cho Cloudflare Pages, ra web/dist-demo
deploy/release.sh   # gói cài đặt cho máy chủ của khách, ra release/
```

Cài lên máy chủ của khách, đăng nhập lần đầu, HTTPS, sao lưu, nâng cấp: xem [docs/HUONG-DAN-CAI-DAT.md](docs/HUONG-DAN-CAI-DAT.md).

| Biến môi trường | Ý nghĩa |
| --- | --- |
| `HOST`, `PORT` | Địa chỉ và cổng (mặc định 127.0.0.1, 5240) |
| `FLINT_CONFIG` | File cấu hình của khách (mặc định `configs/kho/config.json`) |
| `FLINT_DB` | File SQLite (mặc định `flint.sqlite`). File của bản Kho JavaScript mở được luôn, nên sao lưu trước khi chuyển |
| `FLINT_PASSWORD_VERIFIER` | Chỉ cho Kho không bật `accounts`: một mật khẩu chung. Tạo bằng `flint password "mat-khau"`; giá trị `KHO_PASSWORD_VERIFIER` cũ dùng lại được. Để trống thì ai vào được trang cũng dùng được |
| `FLINT_TRUST_PROXY=1` | Khi chạy sau Caddy, Nginx hoặc Cloudflare Tunnel |
| `FLINT_BASE` | Đặt trang ở một đường dẫn con, ví dụ `/kho` |
| `FLINT_COOKIE` | Tên cookie đăng nhập. Đặt khác nhau khi nhiều bản chạy chung một địa chỉ |
| `FLINT_BACKUPS`, `FLINT_BACKUP_KEEP` | Thư mục sao lưu và số bản giữ lại (mặc định 14). `off` để tắt |
| `FLINT_BACKUP_HOOK` | Chương trình nhận đường dẫn của mỗi bản sao lưu mới, để chép sang máy khác |
| `FLINT_BACKUP_DAILY=0` | Không tự sao lưu mỗi ngày, khi đã có lịch bên ngoài |
| `FLINT_DEMO=0` | Tắt dữ liệu mẫu |
| `FLINT_FRAME_ANCESTORS` | Các trang được nhúng ứng dụng trong iframe |

Có tài khoản (`"accounts": true` trong cấu hình): lần đầu mở trang, nhập mã thiết lập mà máy chủ in ra để tạo tài khoản chủ. `flint help` liệt kê các lệnh sao lưu, khôi phục, đặt lại mật khẩu.

`GET /healthz` cho biết máy chủ và dữ liệu có sẵn sàng không.

## Khách mới

```bash
./bin/flint new configs/<khách> --name "Tên cửa hàng" --color "#0f766e"
FLINT_CONFIG=configs/<khách>/config.json ./bin/flint
```

Lệnh này tạo thư mục khách mới từ `configs/kho` và bỏ dữ liệu của bản mẫu. Sửa tiếp trong `config.json` (cách gọi, đơn vị, tiền tố số phiếu), đặt logo và biểu tượng ứng dụng (`icon-192.png`, `icon-512.png`, `icon-maskable-512.png`) trong `configs/<khách>/public/`. Cấu hình sai thì chương trình báo lỗi ngay lúc mở.

## Nghiệp vụ

| Chứng từ | Tác động tồn | Ghi chú |
| --- | --- | --- |
| Phiếu nhập (PN) | + kho nhập | Cập nhật giá vốn bình quân gia quyền (chiết khấu của phiếu làm giảm giá vốn từng mặt hàng), tiền trả NCC, phần còn lại ghi nợ |
| Phiếu xuất (PX) | − kho xuất | Lý do theo cấu hình (bán, nội bộ, sản xuất, hủy…), giá trị theo giá vốn |
| Chuyển kho (CK) | − kho đi, + kho đến | |
| Kiểm kho (KK) | ± chênh lệch | Tồn sổ sách chốt lúc hoàn thành phiếu, ghi giá trị lệch |
| Trả hàng nhập (TH) | − kho | Giảm công nợ NCC |

- Mọi phiếu có trạng thái **Phiếu tạm → Hoàn thành → Đã hủy**. Phiếu tạm sửa/xóa được; hủy phiếu đã hoàn thành sẽ ghi bút toán đảo vào thẻ kho và đưa giá vốn về như chưa có phiếu đó.
- Kho hoặc mặt hàng còn tồn thì chưa ngừng sử dụng được. Khoản trả NCC ghi nhầm hủy được ở trang nhà cung cấp.
- Không cho tồn âm (trừ khi bật trong config); mỗi thao tác chạy trong một transaction SQLite.
- **Thẻ kho** theo từng mã hàng, **công nợ NCC** = nợ đầu kỳ + nhập − trả hàng − thanh toán.
- Xuất tồn kho ra CSV (mở được bằng Excel), in phiếu có chữ ký.

## Cấu trúc

```
internal/kernel/            thứ mọi nghiệp vụ dùng chung: lỗi, số, chữ, mã
internal/platform/          hạ tầng: dữ liệu, đánh số, sự kiện, đường dẫn API, máy chủ web, cấu hình
internal/access/            Tài khoản, phân quyền, nhật ký
internal/inventory/         Kho: chứng từ, thẻ kho, giá vốn
internal/purchasing/        Nhà cung cấp và công nợ
internal/suite/             ghép các nghiệp vụ thành một ứng dụng; máy chủ, demo và test đều bắt đầu từ đây
cmd/flint, cmd/demo         máy chủ; và cùng chương trình đó chạy trong trình duyệt
web/src/domains/<tên>/      trang và api.ts của từng nghiệp vụ, trùng tên với bên Go
web/src/products/           menu, giao diện và các trang của sản phẩm
configs/<khách>/            cấu hình, dữ liệu mẫu, logo
```

Mỗi nghiệp vụ gồm `domain/` (quy tắc thuần Go, không biết tới database hay web), `app/` (việc người dùng làm được), `sqlite/` (lưu và đọc) và `module.go` (đường dẫn API, kiểu cho TypeScript).

Quy ước:

1. **Quy tắc nằm trong `domain`.** Tồn kho chỉ đổi qua `StockCard`, nên tồn và thẻ kho không thể lệch nhau.
2. **Nghiệp vụ chỉ ghi bảng của mình.** Cần nghiệp vụ khác phản ứng thì phát sự kiện: phiếu nhập hoàn thành, `purchasing` tự ghi khoản trả nhà cung cấp. Cần hỏi thì qua một interface trong `ports.go`. Báo cáo được đọc chéo bảng, không được ghi.
3. **Một yêu cầu là một transaction**, kể cả khi đi qua nhiều nghiệp vụ: hoặc xong hết, hoặc không có gì thay đổi.
4. **Kiểu dữ liệu viết một lần ở Go.** `make types` sinh `types.gen.ts`; đổi tên trường ở Go mà quên giao diện thì không build được.
5. **Đổi cấu trúc bảng** là thêm một bước vào cuối `Migrations`, không sửa bước cũ.
6. **Lỗi cho người dùng** dùng `kernel.Invalid(...)`; lỗi khác được ghi log và người dùng chỉ thấy câu chung.

## Demo không cần máy chủ

Demo nằm trên hosting tĩnh, nơi máy chủ Go không chạy được. `cmd/demo` biên dịch chính chương trình Go này sang WebAssembly, chạy trong trình duyệt trên SQLite; mỗi người xem có dữ liệu riêng trên máy họ. Nhờ vậy demo luôn đúng như bản bàn giao, không phải viết nghiệp vụ hai lần, và không mở thêm cổng nào ra internet. Tải lần đầu khoảng 2 MB sau khi nén.

## Chừa chỗ cho dự án lớn hơn

- Dữ liệu đứng sau interface `Store` và `Reports`: thêm bản PostgreSQL cạnh `sqlite/` là chạy được nhiều máy chủ, quy tắc nghiệp vụ không đổi. Đăng nhập, đánh số và phần báo cáo cũng cần bản PostgreSQL. Hiện chưa làm.
- Trợ lý AI có thể gọi đúng các hàm trong `app/` như người dùng, nên chịu cùng quy tắc. Hiện chưa làm.

## Giấy phép

Bảo lưu mọi quyền, xem [LICENSE](LICENSE).
