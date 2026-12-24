# Flint Kho — Module Preset

Module quản lý kho dùng lại được cho nhiều khách: **tồn kho nhiều kho, nhập hàng, xuất kho, chuyển kho, kiểm kho, trả hàng nhập, nhà cung cấp và công nợ**. Quy trình lấy theo KiotClone (Phụ Tùng Tĩnh Mơ) nhưng bỏ mọi thứ riêng của ngành phụ tùng; mọi khác biệt giữa các khách nằm trong một file `kho.config.json`.

Demo: https://kho.danhkhai.io.vn

## Chạy

```bash
npm install
npm run build
npm start            # http://127.0.0.1:5240, tạo kho.sqlite và nạp dữ liệu mẫu nếu demo.enabled
npm test             # kiểm thử nghiệp vụ kho, đăng nhập
npm run dev          # (song song với npm start) giao diện Vite có hot reload
```

### Bản tĩnh (Cloudflare Pages)

```bash
npm run build:static                      # ra dist-static/, không cần server
npx wrangler pages deploy dist-static --project-name flint-kho
```

Bản tĩnh chạy cùng `engine.js` trong trình duyệt bằng SQLite WASM (sql.js); mỗi người xem có bộ dữ liệu demo riêng lưu trong IndexedDB. Dùng cho demo/Module Preset; bàn giao thật thì chạy bản Node.

Yêu cầu Node ≥ 22.23 (dùng `node:sqlite` sẵn có, server không có dependency).

| Biến môi trường | Ý nghĩa |
| --- | --- |
| `PORT`, `HOST` | Cổng và địa chỉ lắng nghe (mặc định 5240, 127.0.0.1) |
| `KHO_DB` | Đường dẫn file SQLite |
| `KHO_CONFIG` | File cấu hình khác thay cho `kho.config.json` |
| `KHO_PASSWORD_VERIFIER` | Bật đăng nhập bằng mật khẩu. Tạo bằng `npm run password -- "mat-khau"` |
| `KHO_DEMO=0` | Tắt dữ liệu mẫu và nút nạp lại dù config bật |
| `KHO_FRAME_ANCESTORS` | Các origin được nhúng module trong iframe (ví dụ portal Flint Preset) |

## Nhân bản cho khách mới

1. Sao chép repo, sửa `kho.config.json`:
   - `brand`: tên, khẩu hiệu, màu nhấn, logo (đặt file trong `public/`).
   - `labels`: cách gọi đối tượng, ví dụ `Vật tư` / `Nguyên liệu` / `Thuốc`, `Kho` / `Chi nhánh`, `Nhà cung cấp` / `Đối tác`.
   - `units`, `issueReasons`, `paymentMethods`, `numbering` (tiền tố số phiếu và mã).
   - `itemFields`: các trường riêng của hàng (thương hiệu, quy cách, hạn dùng, số lô…), hiện trong form và chi tiết hàng.
   - `quantityDecimals`: 0 cho hàng đếm cái, 2–3 cho hàng cân đong.
   - `allowNegativeStock`: cho phép xuất âm hay chặn.
2. Thay `seed/demo.json` bằng dữ liệu mẫu theo ngành của khách (hoặc tắt `demo.enabled` khi bàn giao thật).
3. `npm run build` và chạy. Không cần sửa mã nguồn.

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
engine.js          toàn bộ nghiệp vụ + schema SQLite, dùng chung cho Node và bản tĩnh; giống hệt kho/engine.js của Flint Bán hàng, sửa thì sửa cả hai
server.mjs         HTTP server Node: đăng nhập, API, phục vụ giao diện
src/localApi.js    chạy engine trong trình duyệt (bản tĩnh)
kho.config.json    toàn bộ tùy biến theo khách
seed/demo.json     dữ liệu mẫu
src/               React: pages/Overview, Items (hàng + tồn), Documents (5 loại phiếu), Suppliers, Warehouses (+ cấu hình)
```

## Giấy phép

Bảo lưu mọi quyền. Chỉ được sử dụng khi có sự cho phép bằng văn bản của Flint Software, xem [LICENSE](LICENSE).
