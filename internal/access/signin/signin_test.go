package signin_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"flintsoftware.vn/flint-kho/internal/access"
	"flintsoftware.vn/flint-kho/internal/access/signin"
	"flintsoftware.vn/flint-kho/internal/platform/backup"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/database"
	"flintsoftware.vn/flint-kho/internal/platform/session"
	"flintsoftware.vn/flint-kho/internal/platform/web"
	"flintsoftware.vn/flint-kho/internal/suite"
)

type shop struct {
	*testing.T
	address, folder, code string
	suite                 *suite.Suite
	server                *web.Server
}

func open(t *testing.T, base string, host *signin.Host, notify func(access.Event)) *shop {
	t.Helper()
	return openShop(t, `{"modules":["kho"],"accounts":true,"brand":{"name":"Kho"},"units":["Cái"]}`, base, host, notify)
}

func openShop(t *testing.T, text, base string, host *signin.Host, notify func(access.Event)) *shop {
	t.Helper()
	ctx, folder := context.Background(), t.TempDir()
	file := []byte(text)
	cfg, err := config.Parse(file)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(folder, "a.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := suite.New(ctx, db, cfg, file, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Guard.Notify = notify
	gate := &signin.Accounts{Service: s.Access, Sessions: session.Store{DB: db}, Backups: &backup.Service{DB: db, Dir: filepath.Join(folder, "backups"), Keep: 2, Product: "banhang"}, Host: host}
	code := gate.Prepare(host == nil)
	handler := &web.Server{Config: s.Config, Answer: s.Answer, Gate: gate, Base: base, Files: []fs.FS{fstest.MapFS{"index.html": {Data: []byte(`<base href="/">%NAME%`)}}}, Ready: func(context.Context) error { return nil }}
	server := httptest.NewServer(handler)
	t.Cleanup(func() { server.Close(); db.Close() })
	return &shop{t, server.URL, folder, code, s, handler}
}

type browser struct {
	*shop
	cookie, user string
}

func (b *browser) ask(method, path, body string, headers ...string) (int, string, http.Header) {
	b.Helper()
	r, err := http.NewRequest(method, b.address+path, strings.NewReader(body))
	if err != nil {
		b.Fatal(err)
	}
	r.Header.Set("Cookie", b.cookie)
	r.Header.Set("X-Flint-User", b.user)
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		b.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if c := res.Header.Get("Set-Cookie"); c != "" {
		b.cookie, _, _ = strings.Cut(c, ";")
	}
	return res.StatusCode, string(raw), res.Header
}
func (b *browser) expect(status int, text, method, path, body string, headers ...string) string {
	b.Helper()
	got, out, _ := b.ask(method, path, body, headers...)
	if got != status || !strings.Contains(out, text) {
		b.Fatalf("%s %s: want %d %s, got %d %s", method, path, status, text, got, out[:min(400, len(out))])
	}
	return out
}

func TestFirstRunAndPasswords(t *testing.T) {
	s := open(t, "", nil, nil)
	a, b := &browser{shop: s}, &browser{shop: s}
	a.expect(200, `"setup":true`, "GET", "/api/config", "")
	a.expect(401, "", "GET", "/api/suppliers", "")
	owner := `{"code":"%s","shop":"Shop thật","name":"Chủ","username":"chu","password":"mat-khau-1"}`
	a.expect(403, "Mã thiết lập", "POST", "/api/setup", fmt.Sprintf(owner, "sai"))
	status, _, headers := a.ask("POST", "/api/setup", fmt.Sprintf(owner, s.code))
	if c := headers.Get("Set-Cookie"); status != 201 || !strings.Contains(c, "HttpOnly") || !strings.Contains(c, "SameSite=Lax") {
		t.Fatal(status, c)
	}
	b.expect(404, "", "POST", "/api/setup", fmt.Sprintf(owner, ""))
	a.expect(200, "Shop thật", "GET", "/api/config", "")
	a.expect(200, "Kho chính", "GET", "/api/warehouses", "")

	b.expect(401, "", "POST", "/api/login", `{"username":"chu","password":"sai"}`)
	b.expect(200, "", "POST", "/api/login", `{"username":"CHU","password":"mat-khau-1"}`)
	b.expect(200, "", "GET", "/api/suppliers", "")
	a.expect(400, "hiện tại không đúng", "POST", "/api/me/password", `{"current":"sai","password":"mat-khau-2"}`)
	a.expect(200, "", "POST", "/api/me/password", `{"current":"mat-khau-1","password":"mat-khau-2"}`)
	a.expect(200, "", "GET", "/api/suppliers", "")
	b.expect(401, "", "GET", "/api/suppliers", "") // other devices are signed out
	a.expect(403, "", "POST", "/api/suppliers", `{"name":"X"}`, "Origin", "http://evil.example")
	a.expect(404, "", "POST", "/api/demo/reset", "{}")

	var copies []backup.Copy
	if err := json.Unmarshal([]byte(a.expect(201, "flint-", "POST", "/api/backups", "{}")), &copies); err != nil || len(copies) != 1 {
		t.Fatal(err, copies)
	}
	a.expect(200, "\x1f\x8b", "GET", "/api/backups/"+copies[0].Name, "") // gzip
	a.expect(404, "", "GET", "/api/backups/..%2Fa.sqlite", "")
	b.expect(401, "", "GET", "/api/backups/"+copies[0].Name, "")
	a.expect(201, "", "POST", "/api/suppliers", `{"name":"Sau khi sao lưu"}`, "Idempotency-Key", "khoa-so-mot")
	a.expect(200, "", "POST", "/api/logout", "{}")
	a.expect(401, "", "GET", "/api/suppliers", "")
}

// Who may open what in Flint Kho, asked over HTTP: signing in, each role, a locked account and a new password.
func TestWarehouseAccounts(t *testing.T) {
	s := openShop(t, `{"modules":["kho"],"accounts":true,"brand":{"name":"Kho A"},"units":["Cái"],"issueReasons":[{"id":"sale","label":"Bán"}]}`, "", nil, nil)
	owner, keeper, manager, stranger := &browser{shop: s}, &browser{shop: s}, &browser{shop: s}, &browser{shop: s}
	owner.expect(201, "", "POST", "/api/setup", fmt.Sprintf(`{"code":"%s","shop":"","name":"Chủ","username":"chu","password":"mat-khau-1"}`, s.code))
	made := map[string]string{}
	for name, role := range map[string]string{"thukho": "stock", "quanly": "manager"} {
		var id struct{ ID string }
		json.Unmarshal([]byte(owner.expect(201, "id", "POST", "/api/users", fmt.Sprintf(`{"username":"%s","name":"%s","role":"%s","password":"mat-khau-1"}`, name, name, role))), &id)
		made[name] = id.ID
	}
	keeper.expect(200, "", "POST", "/api/login", `{"username":"thukho","password":"mat-khau-1"}`)
	manager.expect(200, "", "POST", "/api/login", `{"username":"quanly","password":"mat-khau-1"}`)

	for _, path := range []string{"/api/overview", "/api/warehouses", "/api/categories", "/api/items", "/api/stock", "/api/stock.csv", "/api/documents", "/api/suppliers"} {
		stranger.expect(401, "Đăng nhập", "GET", path, "")
		keeper.expect(200, "", "GET", path, "")
	}
	for _, path := range []string{"/api/users", "/api/audit", "/api/backups"} {
		stranger.expect(401, "", "GET", path, "")
		if status, _, _ := keeper.ask("GET", path, ""); status != 403 && status != 404 {
			t.Fatal(path, status)
		}
		if status, _, _ := manager.ask("GET", path, ""); status != 403 && status != 404 {
			t.Fatal(path, status)
		}
		owner.expect(200, "", "GET", path, "")
	}
	for _, x := range [][3]string{{"POST", "/api/items", `{"name":"A","unit":"Cái"}`}, {"POST", "/api/users", `{}`}, {"PUT", "/api/users/" + made["quanly"], `{"password":"mat-khau-9"}`}, {"PUT", "/api/roles", `{"roles":[]}`}, {"PUT", "/api/settings", `{}`}, {"POST", "/api/backups", `{}`}, {"POST", "/api/demo/reset", `{}`}} {
		stranger.expect(401, "", x[0], x[1], x[2])
		if status, _, _ := keeper.ask(x[0], x[1], x[2]); status != 403 && status != 404 {
			t.Fatal(x, status)
		}
	}
	var item, wh, supplier struct{ ID string }
	json.Unmarshal([]byte(manager.expect(201, "", "POST", "/api/items", `{"name":"A","unit":"Cái","price":1000}`)), &item)
	json.Unmarshal([]byte(keeper.expect(201, "", "POST", "/api/warehouses", `{"name":"Kho 2"}`)), &wh)
	json.Unmarshal([]byte(keeper.expect(201, "", "POST", "/api/suppliers", `{"name":"NCC"}`)), &supplier)
	receipt := func(paid int, more string) string {
		return fmt.Sprintf(`{"type":"receipt","warehouse_id":"%s","supplier_id":"%s","complete":true,"paid":%d,"lines":[{"item_id":"%s","qty":2,"unit_cost":500}]%s}`, wh.ID, supplier.ID, paid, item.ID, more)
	}
	var doc struct{ ID string }
	json.Unmarshal([]byte(keeper.expect(201, "", "POST", "/api/documents", receipt(0, ""))), &doc)
	keeper.expect(403, `"need":"money"`, "POST", "/api/documents", receipt(500, "")) // paying is for others, unless a manager agrees
	keeper.expect(201, "", "POST", "/api/documents", receipt(500, `,"approve":{"username":"quanly","password":"mat-khau-1"}`))
	keeper.expect(403, `"need":"cancel"`, "POST", "/api/documents/"+doc.ID+"/cancel", "{}")
	manager.expect(200, "", "POST", "/api/documents/"+doc.ID+"/cancel", "{}")
	owner.expect(200, "quanly", "GET", "/api/audit", "")

	owner.expect(200, "", "PUT", "/api/users/"+made["thukho"], `{"active":false}`)
	keeper.expect(401, "", "GET", "/api/stock", "")
	keeper.expect(401, "", "POST", "/api/login", `{"username":"thukho","password":"mat-khau-1"}`)
	owner.expect(200, "", "PUT", "/api/users/"+made["quanly"], `{"password":"mat-khau-2"}`)
	manager.expect(401, "", "GET", "/api/stock", "")
	manager.expect(200, "", "POST", "/api/login", `{"username":"quanly","password":"mat-khau-2"}`)
	owner.expect(400, "ít nhất một chủ", "PUT", "/api/users/"+ownerID(owner), `{"active":false}`)

	owner.expect(403, "", "POST", "/api/suppliers", `{"name":"X"}`, "Sec-Fetch-Site", "cross-site")
	owner.expect(403, "", "POST", "/api/suppliers", `{"name":"X"}`, "Origin", "null")
	owner.expect(201, "", "POST", "/api/suppliers", `{"name":"X"}`, "Sec-Fetch-Site", "same-origin")
}

func ownerID(b *browser) string {
	var out struct{ User struct{ ID string } }
	json.Unmarshal([]byte(b.expect(200, "", "GET", "/api/config", "")), &out)
	return out.User.ID
}

// Guessing gets slower for one name, and for one address whatever names it tries.
func TestGuessing(t *testing.T) {
	s := open(t, "", nil, nil)
	a := &browser{shop: s}
	a.expect(201, "", "POST", "/api/setup", fmt.Sprintf(`{"code":"%s","shop":"S","name":"Chủ","username":"chu","password":"mat-khau-1"}`, s.code))
	for _, same := range []string{"chu", " chu", "chu  ", "CHU", " Chu "} { // spaces and capitals give no new tries
		a.expect(401, "", "POST", "/api/login", `{"username":"`+same+`","password":"sai"}`)
	}
	a.expect(429, "giây", "POST", "/api/login", `{"username":" CHU","password":"mat-khau-1"}`)
	for i := range 25 {
		a.expect(401, "", "POST", "/api/login", fmt.Sprintf(`{"username":"ten%d","password":"sai"}`, i))
	}
	a.expect(429, "giây", "POST", "/api/login", `{"username":"ten-moi","password":"sai"}`)
	if _, err := s.suite.Access.SignIn(context.Background(), "chu", "mat-khau-1", "10.0.0.9"); err != nil {
		t.Fatal("somebody else was locked out:", err)
	}
}

// Two apps on one machine differ only by their port, which cookies do not look at.
func TestCookieName(t *testing.T) {
	s := open(t, "", nil, nil)
	a := &browser{shop: s}
	s.server.Cookie = "flint_kho_a"
	a.expect(201, "", "POST", "/api/setup", fmt.Sprintf(`{"code":"%s","shop":"S","name":"Chủ","username":"chu","password":"mat-khau-1"}`, s.code))
	if !strings.HasPrefix(a.cookie, "flint_kho_a=") {
		t.Fatal(a.cookie)
	}
	a.expect(200, "", "GET", "/api/suppliers", "")
	s.server.Cookie = "flint_kho_b"
	a.expect(401, "", "GET", "/api/suppliers", "")
}
