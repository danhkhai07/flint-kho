// Package router maps API paths to use cases. It does not depend on net/http, so the same routes
// answer the web server and the browser demo.
package router

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"strings"

	"flintsoftware.vn/flint-kho/internal/kernel"
)

type Request struct {
	Method, Path string
	Query        url.Values
	Body         []byte
	params       map[string]string

	// Only programs with accounts look at these.
	Key      string // the same key sent twice is carried out once
	DemoRole string // the demo shows the shop as each role
	Address  string // where the request comes from
}

func (r *Request) Param(name string) string { return r.params[name] }

// Decode reads the JSON object in the body into v. An empty body is an empty object.
func (r *Request) Decode(v any) error {
	body := strings.TrimSpace(string(r.Body))
	if body == "" {
		return nil
	}
	if body[0] != '{' || json.Unmarshal([]byte(body), v) != nil {
		return kernel.Invalid("Dữ liệu gửi lên không hợp lệ.")
	}
	return nil
}

type Response struct {
	Status   int
	Body     any    // sent as JSON, unless Type is set and Body is a string
	Type     string // content type of a file
	Filename string
	File     string // a large file on the disk, sent in place of Body
	Lasting  bool   // the address changes with the content, so browsers may keep it
	Undo     bool   // a trial run: answer, then take every change back
}

type Handler func(ctx context.Context, r *Request) (Response, error)

func OK(body any, err error) (Response, error) { return Response{Status: 200, Body: body}, err }
func Created(body any, err error) (Response, error) {
	return Response{Status: 201, Body: body}, err
}

type IDReply struct {
	ID string `json:"id"`
}
type DoneReply struct {
	OK bool `json:"ok"`
}

var Done = DoneReply{true}

type route struct {
	method string
	parts  []string
	handle Handler
}
type Router struct{ routes []route }

// Handle adds a route. The pattern is a method and a path, where {name} stands for one part: "PUT /api/items/{id}".
func (r *Router) Handle(pattern string, h Handler) {
	method, path, _ := strings.Cut(pattern, " ")
	r.routes = append(r.routes, route{method, strings.Split(path, "/"), h})
}

func (rt route) match(method string, parts []string) (map[string]string, bool) {
	if rt.method != method || len(rt.parts) != len(parts) {
		return nil, false
	}
	params := map[string]string{}
	for i, p := range rt.parts {
		if strings.HasPrefix(p, "{") && parts[i] != "" {
			params[p[1:len(p)-1]] = parts[i]
		} else if p != parts[i] {
			return nil, false
		}
	}
	return params, true
}

// Match compares a path with a pattern such as /api/items/{id} and returns the parts in braces.
func Match(pattern, path string) (map[string]string, bool) {
	return route{parts: strings.Split(pattern, "/")}.match("", strings.Split(path, "/"))
}

// Do runs the use case behind a request.
func (r *Router) Do(ctx context.Context, req *Request) (Response, error) {
	parts := strings.Split(req.Path, "/")
	for _, rt := range r.routes {
		if params, ok := rt.match(req.Method, parts); ok {
			req.params = params
			return rt.handle(ctx, req)
		}
	}
	return Response{}, kernel.NotFound("")
}

// Serve always gives an answer: refusals carry their message, faults are logged and hidden.
func (r *Router) Serve(ctx context.Context, req *Request) Response {
	res, err := r.Do(ctx, req)
	if err != nil {
		return Failure(req, err)
	}
	return res
}

type ErrorReply struct {
	Error string `json:"error"`
	Need  string `json:"need,omitempty"`
	Twin  string `json:"twin,omitempty"`
}

var statusOf = map[kernel.Kind]int{kernel.KindInvalid: 400, kernel.KindNotFound: 404, kernel.KindUnauthorized: 401,
	kernel.KindForbidden: 403, kernel.KindTooLarge: 413, kernel.KindTooMany: 429, kernel.KindConflict: 409}

func Failure(req *Request, err error) Response {
	if e := kernel.AsError(err); e != nil {
		return Response{Status: statusOf[e.Kind], Body: ErrorReply{e.Message, e.Need, e.Twin}}
	}
	if !errors.Is(err, context.Canceled) {
		slog.Error("request failed", "method", req.Method, "path", req.Path, "error", err)
	}
	return Response{Status: 500, Body: ErrorReply{Error: "Có lỗi xảy ra, hãy thử lại."}}
}

// Save adds the usual pair: POST path makes a new one, PUT path/{id} changes one. Both answer with the id.
func Save[In any](r *Router, path string, save func(ctx context.Context, id string, in In) (string, error)) {
	handle := func(ctx context.Context, q *Request) (IDReply, error) {
		var in In
		if err := q.Decode(&in); err != nil {
			return IDReply{}, err
		}
		id, err := save(ctx, q.Param("id"), in)
		return IDReply{id}, err
	}
	r.Handle("POST "+path, func(ctx context.Context, q *Request) (Response, error) { return Created(handle(ctx, q)) })
	r.Handle("PUT "+path+"/{id}", func(ctx context.Context, q *Request) (Response, error) { return OK(handle(ctx, q)) })
}

// Create answers a POST with the thing that was made.
func Create[In, View any](save func(ctx context.Context, in In) (string, error), view func(ctx context.Context, id string) (View, error)) Handler {
	return func(ctx context.Context, q *Request) (Response, error) {
		var in In
		if err := q.Decode(&in); err != nil {
			return Response{}, err
		}
		id, err := save(ctx, in)
		if err != nil {
			return Response{}, err
		}
		return Created(view(ctx, id))
	}
}

// Change answers with the thing as it is afterwards.
func Change[In, View any](do func(ctx context.Context, id string, in In) error, view func(ctx context.Context, id string) (View, error)) Handler {
	return func(ctx context.Context, q *Request) (Response, error) {
		var in In
		if err := q.Decode(&in); err != nil {
			return Response{}, err
		}
		if err := do(ctx, q.Param("id"), in); err != nil {
			return Response{}, err
		}
		return OK(view(ctx, q.Param("id")))
	}
}
