// Package web serves the application over HTTP: sign-in, the API, the web app and what makes it installable.
package web

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/router"
)

type Server struct {
	Config         *config.Live
	Gate           Gate
	Answer         func(ctx context.Context, req *router.Request, person *config.Person) router.Response // for people who are in
	Public         func(v *Visit) (router.Response, bool)                                                // answers what needs no sign-in and may come from other sites; may be nil
	Files          []fs.FS                                                                               // looked through in order: the client's own files first, then the built web app
	Base           string                                                                                // where the app lives on the site, such as /ban-hang; usually empty
	TrustProxy     bool                                                                                  // behind Caddy, Nginx or a tunnel, which say who the visitor is
	Cookie         string                                                                                // name of the cookie; another one for each app on the same host, because browsers do not tell ports apart
	FrameAncestors string                                                                                // sites that may show the app in a frame
	Ready          func(ctx context.Context) error
}

const maxBody, maxImport = 512_000, 6_000_000

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	ancestors := s.FrameAncestors
	if ancestors == "" {
		ancestors = "'self'"
	}
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors "+ancestors)
	defer func() {
		if e := recover(); e != nil {
			slog.Error("panic", "method", r.Method, "path", r.URL.Path, "error", e)
			reply(w, r, router.Response{Status: 500, Body: router.ErrorReply{Error: "Có lỗi xảy ra, hãy thử lại."}})
		}
	}()
	if s.Base != "" {
		rest, ok := strings.CutPrefix(r.URL.Path, s.Base)
		if !ok || rest != "" && rest[0] != '/' {
			http.NotFound(w, r)
			return
		}
		inside := *r.URL
		inside.Path = cmp.Or(rest, "/")
		r = r.Clone(r.Context())
		r.URL = &inside
	}
	switch {
	case r.URL.Path == "/healthz":
		if err := s.Ready(r.Context()); err != nil {
			slog.Error("not ready", "error", err)
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		io.WriteString(w, "ok")
	case strings.HasPrefix(r.URL.Path, "/api/"):
		h.Set("Cache-Control", "no-store")
		reply(w, r, s.api(w, r))
	case r.Method != http.MethodGet && r.Method != http.MethodHead:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	case r.URL.Path == "/manifest.webmanifest":
		h.Set("Cache-Control", "no-cache")
		h.Set("Content-Type", "application/manifest+json")
		json.NewEncoder(w).Encode(s.Config.Get().Manifest(s.Base))
	default:
		s.file(w, r)
	}
}

func reply(w http.ResponseWriter, r *http.Request, res router.Response) {
	if res.File != "" {
		w.Header().Set("Content-Type", res.Type)
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": res.Filename}))
		http.NewResponseController(w).SetWriteDeadline(time.Now().Add(time.Hour)) // a slow line needs longer than a page does
		http.ServeFile(w, r, res.File)
		return
	}
	if text, ok := res.Body.(string); ok && res.Type != "" {
		w.Header().Set("Content-Type", res.Type)
		if res.Filename != "" {
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": res.Filename}))
		}
		if res.Lasting {
			w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		}
		w.WriteHeader(res.Status)
		io.WriteString(w, text)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(res.Status)
	json.NewEncoder(w).Encode(res.Body)
}

func (s *Server) api(w http.ResponseWriter, r *http.Request) router.Response {
	visit := &Visit{Request: &router.Request{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query()}, W: w, R: r, base: s.Base, cookie: cmp.Or(s.Cookie, "flint_session"), trustProxy: s.TrustProxy}
	req := visit.Request
	fail := func(err error) router.Response { return router.Failure(req, err) }
	req.Address = visit.address()
	if s.Public != nil {
		if res, ok := s.Public(visit); ok {
			return res
		}
	}
	if r.Method != http.MethodGet && !visit.SameSite() {
		return fail(kernel.Refuse(kernel.KindForbidden, "Yêu cầu không hợp lệ."))
	}
	limit := int64(maxBody)
	if strings.HasPrefix(req.Path, "/api/import/") {
		limit = maxImport
	}
	var err error
	if req.Body, err = io.ReadAll(http.MaxBytesReader(w, r.Body, limit)); err != nil {
		return fail(kernel.Refuse(kernel.KindTooLarge, "Nội dung quá lớn."))
	}
	req.Key, req.DemoRole = r.Header.Get("Idempotency-Key"), r.Header.Get("X-Demo-Role")
	person, auth, err := s.Gate.Enter(visit)
	if err != nil {
		return fail(err)
	}
	if req.Path == "/api/config" && req.Method == "GET" {
		return router.Response{Status: 200, Body: s.Config.Get().For(person, auth)}
	}
	if res, ok, err := s.Gate.Handle(visit, person, auth); err != nil {
		return fail(err)
	} else if ok {
		return res
	}
	if !auth.SignedIn {
		return fail(kernel.Refuse(kernel.KindUnauthorized, "Đăng nhập để tiếp tục."))
	}
	return s.Answer(r.Context(), req, person)
}

func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name != "" && name != "index.html" && !strings.HasPrefix(path.Base(name), ".") {
		for _, dir := range s.Files {
			raw, err := fs.ReadFile(dir, name)
			if err != nil {
				continue
			}
			kind := mime.TypeByExtension(path.Ext(name))
			if kind == "" {
				kind = "application/octet-stream"
			}
			w.Header().Set("Content-Type", kind)
			w.Header().Set("Cache-Control", "no-cache")
			if strings.HasPrefix(name, "assets/") { // these names change with their content
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			w.Write(raw)
			return
		}
		if strings.HasPrefix(name, "assets/") {
			http.NotFound(w, r)
			return
		}
	}
	// Every other address is a page of the web app, which reads the address itself.
	page, err := fs.ReadFile(s.Files[len(s.Files)-1], "index.html")
	if err != nil {
		http.Error(w, "The web app is not built yet: run make web, then build again.", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(s.Config.Get().BrandPage(page, s.Base))
}
