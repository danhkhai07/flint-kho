//go:build js

// Command demo is the whole Go application compiled to WebAssembly. It answers the same API inside the browser,
// so a demo can live on a static host while every visitor has their own data. See web/src/demo/transport.ts.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"syscall/js"

	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/database"
	"flintsoftware.vn/flint-kho/internal/platform/router"
	"flintsoftware.vn/flint-kho/internal/suite"
)

func main() {
	// flintOpen(database, config, seed) returns {handle} or {error}.
	js.Global().Set("flintOpen", js.FuncOf(func(_ js.Value, args []js.Value) any {
		s, err := open(args[0], []byte(args[1].String()), []byte(args[2].String()))
		if err != nil {
			return map[string]any{"error": err.Error()}
		}
		// handle(method, address, body, key, role): the key makes a request sent twice count once, the role is the
		// person that the visitor plays.
		return map[string]any{"handle": js.FuncOf(func(_ js.Value, args []js.Value) any {
			return answer(s, &router.Request{Method: args[0].String(), Body: []byte(args[2].String()), Key: args[3].String(), DemoRole: args[4].String()}, args[1].String())
		})}
	}))
	select {}
}

func open(raw js.Value, file, seed []byte) (*suite.Suite, error) {
	cfg, err := config.Parse(file)
	if err != nil {
		return nil, err
	}
	cfg.Demo.Enabled, cfg.Demo.Local = true, true
	return suite.New(context.Background(), database.OpenJS(raw), cfg, file, seed)
}

func answer(s *suite.Suite, req *router.Request, target string) any {
	ctx := context.Background()
	u, err := url.Parse(target)
	if err != nil {
		return encode(router.Failure(req, err))
	}
	req.Path, req.Query = u.Path, u.Query()
	auth := config.Auth{Mode: config.Open, SignedIn: true}
	var person *config.Person
	if s.Access != nil {
		auth.Mode = config.DemoMode
		if person, err = s.Access.DemoPerson(ctx, req.DemoRole); err != nil {
			return encode(router.Failure(req, err))
		}
	}
	if req.Path == "/api/config" {
		return encode(router.Response{Status: 200, Body: s.Config.Get().For(person, auth)})
	}
	return encode(s.Answer(ctx, req, person))
}

func encode(r router.Response) any {
	text, isText := r.Body.(string)
	if !isText || r.Type == "" {
		var b bytes.Buffer
		if err := json.NewEncoder(&b).Encode(r.Body); err != nil {
			return map[string]any{"status": 500, "type": "application/json", "body": `{"error":"Có lỗi xảy ra, hãy thử lại."}`}
		}
		r.Type, text = "application/json", b.String()
	}
	return map[string]any{"status": r.Status, "type": r.Type, "body": text}
}
