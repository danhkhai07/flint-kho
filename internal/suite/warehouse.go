package suite

import (
	"context"
	"slices"

	"flintsoftware.vn/flint-kho/internal/access"
	stock "flintsoftware.vn/flint-kho/internal/inventory/app"
	"flintsoftware.vn/flint-kho/internal/platform/config"
)

// Accounts for the warehouse on its own (Flint Kho), which runs with one password for the whole shop unless
// "accounts" is on in config.json.

var warehousePermissions = []config.Option{
	{ID: "stock", Label: "Nhập, xuất, chuyển, kiểm kho"}, {ID: "prices", Label: "Thêm, sửa hàng và giá"}, {ID: "money", Label: "Trả tiền nhà cung cấp"},
	{ID: "cancel", Label: "Hủy chứng từ"}, {ID: "reports", Label: "Xem tổng quan"}, {ID: "settings", Label: "Cấu hình, nhật ký"}, {ID: "users", Label: "Quản lý tài khoản"},
}

func (s *Suite) addWarehouse(ctx context.Context, file []byte) error {
	return s.addAccess(ctx, file, &access.Policy{
		Place: "kho", Permissions: warehousePermissions,
		Roles: []config.Role{
			{ID: access.Owner, Label: "Chủ kho", Can: allBut(warehousePermissions)},
			{ID: "manager", Label: "Quản lý", Can: allBut(warehousePermissions, "settings", "users")},
			{ID: "stock", Label: "Thủ kho", Can: []string{"stock"}},
		},
		Approval: map[string]string{"cancel": "Hủy chứng từ", "money": "Trả tiền nhà cung cấp"},
		// Whoever opens these pages sees what goods cost, so nothing is hidden and the file needs no right of its own.
		Rules:   slices.Concat([]access.Rule{{Route: "GET /api/stock.csv", Can: "stock|reports"}}, warehouseRules, accountRules),
		Targets: warehouseTargets,
		Check: func(ctx context.Context, a *access.Action) error {
			if !about(a, "documents") || a.Step || a.Method == "DELETE" {
				return nil
			}
			var in stock.DocumentInput
			if err := a.Decode(&in); err != nil || in.Paid.Float() == 0 {
				return err
			}
			return a.Demand(ctx, "money") // a receipt can pay the supplier at once
		},
		Detail: func(_ context.Context, a *access.Action) (string, error) { return s.describe(a), nil },
	}, nil)
}
