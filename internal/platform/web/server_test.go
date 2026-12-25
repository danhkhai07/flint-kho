package web_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"io/fs"

	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/database"
	"flintsoftware.vn/flint-kho/internal/platform/password"
	"flintsoftware.vn/flint-kho/internal/platform/session"
	"flintsoftware.vn/flint-kho/internal/platform/web"
	"flintsoftware.vn/flint-kho/internal/suite"
)

func serve(t *testing.T, typed string) func(method, path, body string, headers ...string) *httptest.ResponseRecorder {
	ctx := context.Background()
	file := []byte(`{"brand":{"name":"Kho \"Anh & Em\"","accent":"#123456"}}`)
	cfg, err := config.Parse(file)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(t.TempDir() + "/a.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s, err := suite.New(ctx, db, cfg, file, nil)
	if err != nil {
		t.Fatal(err)
	}
	verifier := ""
	if typed != "" {
		verifier, _ = password.Hash(typed)
	}
	gate, err := web.NewSharedPassword(session.Store{DB: db}, verifier)
	if err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{"index.html": {Data: []byte("<title>%NAME%</title>%ACCENT%")}, "assets/a.js": {Data: []byte("1")}, ".secret": {Data: []byte("x")}}
	handler := &web.Server{Config: s.Config, Answer: s.Answer, Gate: gate, Files: []fs.FS{files}, Ready: func(context.Context) error { return nil }}
	return func(method, path, body string, headers ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://shop.example"+path, strings.NewReader(body))
		for i := 0; i < len(headers); i += 2 {
			r.Header.Set(headers[i], headers[i+1])
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
}

func expect(t *testing.T, w *httptest.ResponseRecorder, status int, text string) {
	t.Helper()
	if w.Code != status || !strings.Contains(w.Body.String(), text) {
		t.Fatalf("want %d with %q, got %d %s", status, text, w.Code, w.Body)
	}
}

func TestSignIn(t *testing.T) {
	call := serve(t, "dung-roi")
	expect(t, call("GET", "/api/stock", ""), 401, "Đăng nhập")
	expect(t, call("GET", "/api/config", ""), 200, `"auth":{"mode":"password","signedIn":false,"setup":false}`)
	plain := call("POST", "/api/login", `{"password":"dung-roi"}`)
	expect(t, plain, 200, "")
	cookie := plain.Header().Get("Set-Cookie")
	if strings.Contains(cookie, "Secure") || !strings.Contains(cookie, "HttpOnly") {
		t.Fatal(cookie)
	}
	if c := call("POST", "/api/login", `{"password":"dung-roi"}`, "X-Forwarded-Proto", "https").Header().Get("Set-Cookie"); !strings.Contains(c, "Secure") {
		t.Fatal(c)
	}
	value, _, _ := strings.Cut(cookie, ";")
	expect(t, call("GET", "/api/stock", "", "Cookie", value), 200, "[]")
	expect(t, call("POST", "/api/demo/reset", "", "Cookie", value), 404, "")
	for range 5 {
		expect(t, call("POST", "/api/login", `{"password":"sai"}`), 401, "")
	}
	expect(t, call("POST", "/api/login", `{"password":"dung-roi"}`), 429, "giây")
}

func TestRequests(t *testing.T) {
	call := serve(t, "")
	for _, origin := range []string{"null", "http://evil.example"} {
		expect(t, call("POST", "/api/warehouses", `{"name":"x"}`, "Origin", origin), 403, "")
	}
	expect(t, call("POST", "/api/warehouses", `{"name":"Kho mới","code":"K01"}`, "Origin", "http://shop.example"), 201, "id")
	expect(t, call("POST", "/api/warehouses", `{"name":"x","code":"K01"}`), 400, "đã tồn tại")
	expect(t, call("GET", "/api/none", ""), 404, "")
	expect(t, call("POST", "/api/warehouses", `[1]`), 400, "")
	expect(t, call("POST", "/api/warehouses", strings.Repeat(" ", 600_000)), 413, "")
}

func TestPages(t *testing.T) {
	call := serve(t, "")
	expect(t, call("GET", "/ton-kho", ""), 200, "<title>Kho &#34;Anh &amp; Em&#34;</title>#123456")
	expect(t, call("GET", "/assets/a.js", ""), 200, "1")
	expect(t, call("GET", "/assets/old.js", ""), 404, "") // an old page must not get html for a script
	expect(t, call("GET", "/.secret", ""), 200, "<title>")
	expect(t, call("GET", "/manifest.webmanifest", ""), 200, `"theme_color":"#123456"`)
	expect(t, call("GET", "/healthz", ""), 200, "ok")
}
