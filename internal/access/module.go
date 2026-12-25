package access

import (
	"bytes"
	"context"
	"encoding/json"

	"flintsoftware.vn/flint-kho/internal/platform/router"
)

const Name = "access"

func Routes(r *router.Router, s *Service) {
	r.Handle("GET /api/users", func(ctx context.Context, q *router.Request) (router.Response, error) { return router.OK(s.Users(ctx)) })
	save := func(ctx context.Context, q *router.Request) (router.IDReply, error) {
		var in UserInput
		if err := q.Decode(&in); err != nil {
			return router.IDReply{}, err
		}
		id, err := s.SaveUser(ctx, q.Param("id"), in, Asker(ctx))
		return router.IDReply{ID: id}, err
	}
	r.Handle("POST /api/users", func(ctx context.Context, q *router.Request) (router.Response, error) {
		return router.Created(save(ctx, q))
	})
	r.Handle("PUT /api/users/{id}", func(ctx context.Context, q *router.Request) (router.Response, error) { return router.OK(save(ctx, q)) })
	r.Handle("PUT /api/roles", func(ctx context.Context, q *router.Request) (router.Response, error) {
		var in RolesInput
		if err := q.Decode(&in); err != nil {
			return router.Response{}, err
		}
		return router.OK(router.Done, s.SaveRoles(ctx, in))
	})
	r.Handle("GET /api/audit", func(ctx context.Context, q *router.Request) (router.Response, error) {
		return router.OK(s.Audit(ctx, q.Query))
	})
	r.Handle("PUT /api/settings", func(ctx context.Context, q *router.Request) (router.Response, error) {
		var in map[string]json.RawMessage
		if err := q.Decode(&in); err != nil {
			return router.Response{}, err
		}
		delete(in, "approve")
		_, err := s.Settings.Save(ctx, in)
		return router.OK(router.Done, err)
	})
}

// SettingKeys lists which settings a request changes, for the log.
func SettingKeys(a *Action) []string {
	keys := []string{}
	d := json.NewDecoder(bytes.NewReader(a.Body))
	d.Token()
	for d.More() { // in the order they were sent
		t, err := d.Token()
		if err != nil {
			break
		}
		if key, ok := t.(string); ok && key != "approve" {
			keys = append(keys, key)
		}
		var skip json.RawMessage
		if d.Decode(&skip) != nil {
			break
		}
	}
	return keys
}

var Types = []any{UserInput{}, UsersView{}, RolesInput{}, AuditView{}, SetupInput{}}
