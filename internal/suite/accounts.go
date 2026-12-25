package suite

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"flintsoftware.vn/flint-kho/internal/access"
	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/database"
	"flintsoftware.vn/flint-kho/internal/platform/settings"
)

// What every product with accounts has: people, roles, a log, and settings that are changed on screen.

// addAccess gives a product accounts, a log and settings that are changed on screen.
func (s *Suite) addAccess(ctx context.Context, file []byte, policy *access.Policy, more []settings.Definition) (err error) {
	if err := s.migrate(ctx, part{"settings", settings.Migrations}, part{access.Name, access.Migrations}); err != nil {
		return err
	}
	if s.settings, err = settings.New(s.DB, s.Config, file); err != nil {
		return err
	}
	s.Access = &access.Service{DB: s.DB, Live: s.Config, Settings: s.settings, Policy: policy, Demo: s.seed != nil}
	s.settings.Definitions = slices.Concat(more, settings.Common) // the first with a name counts
	s.settings.Derive = []func(context.Context, *config.Config) error{s.Access.DeriveRoles, s.derivePeople}
	s.settings.Guards = []func(context.Context, *config.Config, []string) error{func(_ context.Context, next *config.Config, _ []string) error { return settings.CheckTax(next) }}
	if _, err := s.settings.Refresh(ctx); err != nil {
		return err
	}
	s.Guard = &access.Guard{Service: s.Access, Router: s.Router}
	access.Routes(s.Router, s.Access)
	s.tables = append(s.tables, "settings", "requests", "users")
	return nil
}

// derivePeople lets everyone who may sell be put on an order, beside the names that were typed in, and notes who can
// look after customers. In a garage it is about who receives vehicles and who repairs them.
func (s *Suite) derivePeople(ctx context.Context, c *config.Config) error {
	c.Staff = c.Salespeople
	c.Salespeople, c.Technicians = slices.Clone(c.Salespeople), slices.Clone(c.Technicians)
	users, err := database.All[config.Carer](ctx, s.DB, "SELECT id, name, role FROM users WHERE active=1 ORDER BY created_at, name")
	for _, u := range users {
		may := func(permission string) bool {
			return slices.ContainsFunc(c.Roles, func(r config.Role) bool { return r.ID == u.Role && slices.Contains(r.Can, permission) })
		}
		if may("sell") && !slices.Contains(c.Salespeople, u.Name) {
			c.Salespeople = append(c.Salespeople, u.Name)
		}
	}
	return err
}

func allBut(permissions []config.Option, left ...string) []string {
	out := []string{}
	for _, p := range permissions {
		if !slices.Contains(left, p.ID) {
			out = append(out, p.ID)
		}
	}
	return out
}

// pages is for whatever most people need to look something up.
const pages = "sell|money|stock|reports|prices"

// warehouseRules are the pages of the warehouse, which every product with accounts has.
var warehouseRules = []access.Rule{
	{Route: "GET /api/categories /api/warehouses /api/items /api/items/{id} /api/items/{id}/image /api/stock", Can: pages},
	{Route: "GET /api/overview", Can: "reports|stock"},
	{Route: "GET /api/stock.csv", Can: "stock&cost"},
	{Route: "GET /api/suppliers /api/suppliers/{id} /api/documents /api/documents/{id}", Can: "stock"},
	{Route: "POST /api/items", Can: "prices", Label: "Thêm hàng", Event: "item.created"},
	{Route: "PUT /api/items/{id}", Can: "prices", Label: "Sửa hàng", Event: "item.updated"},
	{Route: "PUT /api/items/{id}/image", Can: "prices", Event: "item.updated"},
	{Route: "POST /api/warehouses", Can: "stock", Label: "Thêm kho", Event: "warehouse.changed"},
	{Route: "PUT /api/warehouses/{id}", Can: "stock", Label: "Sửa kho", Event: "warehouse.changed"},
	{Route: "POST /api/suppliers", Can: "stock", Label: "Thêm nhà cung cấp", Event: "supplier.changed"},
	{Route: "PUT /api/suppliers/{id}", Can: "stock", Label: "Sửa nhà cung cấp", Event: "supplier.changed"},
	{Route: "POST /api/suppliers/{id}/payments", Can: "stock&money", Label: "Trả tiền nhà cung cấp", Event: "supplier.paid"},
	{Route: "POST /api/suppliers/{id}/payments/{payment}/cancel", Can: "stock&cancel", Label: "Hủy khoản trả nhà cung cấp", Event: "supplier.paid"},
	{Route: "POST /api/documents", Can: "stock", Label: "Lập phiếu kho", Event: "stock.changed"},
	{Route: "PUT /api/documents/{id}", Can: "stock", Label: "Sửa phiếu kho", Event: "stock.changed"},
	{Route: "DELETE /api/documents/{id}", Can: "stock", Label: "Xóa phiếu kho tạm", Event: "stock.changed"},
	{Route: "POST /api/documents/{id}/complete", Can: "stock", Label: "Hoàn thành phiếu kho", Event: "stock.changed"},
	{Route: "POST /api/documents/{id}/cancel", Can: "stock&cancel", Label: "Hủy phiếu kho", Event: "stock.changed"},
}

// accountRules are about the program itself.
var accountRules = []access.Rule{
	{Route: "GET /api/me", Can: access.Anyone},
	{Route: "GET /api/users", Can: "users"},
	{Route: "POST /api/users", Can: "users", Label: "Thêm tài khoản", Event: "user.changed"},
	{Route: "PUT /api/users/{id}", Can: "users", Label: "Sửa tài khoản", Event: "user.changed"},
	{Route: "PUT /api/roles", Can: "users", Label: "Sửa quyền", Event: "user.changed"},
	{Route: "PUT /api/settings", Can: "settings", Label: "Sửa cấu hình", Event: "settings.changed"},
	{Route: "GET /api/audit", Can: "settings"},
	{Route: "POST /api/demo/reset", Can: "settings", Label: "Nạp lại dữ liệu mẫu", Event: "demo.reset"},
}

var warehouseTargets = []access.Target{{Prefix: "items", Table: "items", Column: "name"}, {Prefix: "warehouses", Table: "warehouses", Column: "name"}, {Prefix: "suppliers", Table: "suppliers", Column: "name"},
	{Prefix: "documents", Table: "documents", Column: "number"}, {Prefix: "users", Table: "users", Column: "name"}}

// secret are the figures that only people with the right "cost" get to see.
var secret = []string{"cost", "unit_cost", "current_cost", "value", "profit", "stock_value", "subtotal_cost", "in_value", "out_value"}

func about(a *access.Action, things ...string) bool {
	return slices.ContainsFunc(things, func(t string) bool { return a.Path == "/api/"+t || strings.HasPrefix(a.Path, "/api/"+t+"/") })
}

// checkPaid asks for the right to handle money when a receipt also pays the supplier. A draft that someone with that
// right has filled in may still be changed and completed, as long as the payment stays as it was.
func checkPaid(ctx context.Context, db *database.DB, a *access.Action) error {
	if !about(a, "documents") || a.Step || a.Method != "POST" && a.Method != "PUT" || access.May(a.Person, "money") {
		return nil
	}
	var in struct {
		Paid       kernel.Num `json:"paid"`
		SupplierID string     `json:"supplier_id"`
	}
	if err := a.Decode(&in); err != nil {
		return err
	}
	if in.Paid.Float() <= 0 {
		return nil
	}
	same, err := database.Exists(ctx, db, "SELECT 1 FROM documents WHERE id=? AND paid=? AND supplier_id=?", a.ID, in.Paid.Float(), in.SupplierID)
	if same || err != nil {
		return err
	}
	return a.Demand(ctx, "money")
}

func change(label string, from, to int64) string {
	return fmt.Sprintf("%s %s thành %s", label, kernel.FormatVN(float64(from)), kernel.FormatVN(float64(to)))
}

// describe is the part of the log that is the same in every product.
func (s *Suite) describe(a *access.Action) string {
	switch {
	case about(a, "settings"):
		return s.settings.Names(access.SettingKeys(a))
	case about(a, "import"):
		var in struct {
			Rows []json.RawMessage `json:"rows"`
		}
		a.Decode(&in)
		return fmt.Sprintf("%d dòng", len(in.Rows))
	}
	return ""
}
