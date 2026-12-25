package access

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"time"

	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/database"
	"flintsoftware.vn/flint-kho/internal/platform/router"
)

// Policy is what a product says about its people and pages.
type Policy struct {
	Place       string // what people call where they work; "cửa hàng" when empty
	Permissions []config.Option
	Roles       []config.Role     // to begin with; the first one is the owner
	Approval    map[string]string // what a manager can approve on the spot, in words
	Rules       []Rule            // the first that fits counts; what fits none is for the owner only
	Targets     []Target
	Secret      []string // names of figures that only people with "cost" may see

	// Read refuses pages that a role may see, but not this person. May be nil.
	Read func(ctx context.Context, person *config.Person, path string) error
	// Check looks at what is about to happen and asks for more rights with Demand.
	Check func(ctx context.Context, a *Action) error
	// Settle looks at what has just happened, right before it is stored for good.
	Settle func(ctx context.Context, a *Action) error
	// Detail adds to the log what has changed.
	Detail func(ctx context.Context, a *Action) (string, error)
}

// Rule is one or more addresses that the same people may use: "POST /api/orders /api/quotes".
type Rule struct {
	Route string
	Can   string // see May
	Label string // what the log says; empty for steps too small to log
	Event string // what other programs are told
	// Choose is for addresses where it depends on what is sent.
	Choose func(a *Action) (can, label string)
}

// Target says which table holds the name of the thing an address is about.
type Target struct{ Prefix, Table, Column string }

// Event is what other programs are told after something has been saved.
type Event struct {
	Type   string          `json:"type"`
	Target string          `json:"target"`
	User   config.Option   `json:"user"`
	Path   string          `json:"path"`
	Data   json.RawMessage `json:"data"`
}

func (p *Policy) place() string { return cmp.Or(p.Place, "cửa hàng") }

func (p *Policy) knows(permission string) bool {
	return slices.ContainsFunc(p.Permissions, func(o config.Option) bool { return o.ID == permission })
}

func (p *Policy) rule(method, path string) (*Rule, map[string]string) {
	for i := range p.Rules {
		allowed, paths, _ := strings.Cut(p.Rules[i].Route, " ")
		if allowed != method {
			continue
		}
		for pattern := range strings.FieldsSeq(paths) {
			if params, ok := router.Match(pattern, path); ok {
				return &p.Rules[i], params
			}
		}
	}
	return nil, nil
}

// Action is one change that someone asks for.
type Action struct {
	*router.Request
	Person   *config.Person
	Approver *config.Person // set once a manager has typed their password and was needed
	Rule     *Rule
	ID       string // the thing it is about; for something new, set after it is made
	Step     bool   // more than saving: /api/orders/{id}/cancel
	Before   any    // for Check to remember how things were
	Reply    router.Response
	guard    *Guard
	approve  *credentials
}
type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type actionKey struct{}

// Current is the change being carried out, or nil while a page is only read.
func Current(ctx context.Context) *Action { a, _ := ctx.Value(actionKey{}).(*Action); return a }

// Guard stands in front of the router.
type Guard struct {
	*Service
	Router *router.Router
	Notify func(Event) // called after the change is stored; may be nil
}

// Demand goes on when the person may do this, or when a manager types their password.
func (a *Action) Demand(ctx context.Context, permission string) error {
	return a.demand(ctx, permission, permission)
}

func (a *Action) demand(ctx context.Context, permission, rule string) error {
	if May(a.Person, rule) || a.Approver != nil && May(a.Approver, rule) {
		return nil
	}
	words := a.guard.Policy.Approval[permission]
	refuse := func(message string) error {
		return &kernel.Error{Kind: kernel.KindForbidden, Message: message, Need: permission}
	}
	if a.approve != nil && a.Approver == nil {
		u, err := a.guard.CheckPassword(ctx, a.approve.Username, a.approve.Password, a.Address)
		if err != nil {
			if e := kernel.AsError(err); e != nil {
				return refuse(e.Message)
			}
			return err
		}
		if a.Approver = a.guard.Person(u.ID, u.Name, u.Username, u.Role); a.Approver != nil && May(a.Approver, rule) {
			return nil
		}
	}
	if words == "" {
		return kernel.Refuse(kernel.KindForbidden, "Bạn không có quyền làm việc này.")
	}
	return refuse(words + " cần người có quyền duyệt.")
}

var errUndo = errors.New("trial run")
var isKey = regexp.MustCompile(`^[\w-]{8,80}$`)

// Serve carries out a request for someone who has signed in.
func (g *Guard) Serve(ctx context.Context, req *router.Request, person *config.Person) router.Response {
	if person == nil {
		return router.Failure(req, kernel.Refuse(kernel.KindUnauthorized, "Đăng nhập để tiếp tục."))
	}
	if req.Method == "GET" {
		var res router.Response
		err := g.DB.Read(ctx, func(ctx context.Context) (err error) {
			if g.Policy.Read != nil {
				if err := g.Policy.Read(ctx, person, req.Path); err != nil {
					return err
				}
			}
			if rule, _ := g.Policy.rule(req.Method, req.Path); !May(person, "") && (rule == nil || !May(person, rule.Can)) {
				return kernel.Refuse(kernel.KindForbidden, "Bạn không có quyền xem phần này.")
			}
			res, err = g.Router.Do(context.WithValue(ctx, personKey{}, person), req)
			return err
		})
		if err != nil {
			return router.Failure(req, err)
		}
		return g.hide(req.Path, person, res)
	}
	a := &Action{Request: req, Person: person, guard: g}
	var event *Event
	err := g.DB.Tx(ctx, func(ctx context.Context) error {
		var err error
		event, err = g.change(context.WithValue(context.WithValue(ctx, personKey{}, person), actionKey{}, a), a)
		if err == nil && a.Reply.Undo {
			err = errUndo
		}
		return err
	})
	if err != nil && err != errUndo {
		return router.Failure(req, err)
	}
	if event != nil && err == nil && g.Notify != nil {
		g.Notify(*event)
	}
	return a.Reply
}

type personKey struct{}

// Asker is the person a request is carried out for.
func Asker(ctx context.Context) *config.Person {
	p, _ := ctx.Value(personKey{}).(*config.Person)
	return p
}

func (g *Guard) change(ctx context.Context, a *Action) (*Event, error) {
	route := a.Method + " " + a.Path
	if a.Key != "" {
		done, err := g.replay(ctx, a, route)
		if done || err != nil {
			return nil, err
		}
	}
	var sent struct {
		Approve *credentials `json:"approve"`
	}
	if err := a.Decode(&sent); err != nil {
		return nil, err
	}
	a.approve = sent.Approve
	rule, params := g.Policy.rule(a.Method, a.Path)
	if rule == nil {
		rule = &Rule{Can: "-"} // nobody has this right, the owner does not need it
	}
	a.Rule, a.ID = rule, params["id"]
	a.Step = strings.Count(a.Path, "/") > 3
	can, label := rule.Can, rule.Label
	if rule.Choose != nil {
		can, label = rule.Choose(a)
	}
	ask := ""
	for _, p := range strings.FieldsFunc(can, func(r rune) bool { return r == '|' || r == '&' }) {
		if g.Policy.Approval[p] != "" && (can == p || !slices.Contains(a.Person.Can, p)) {
			ask = p
			break
		}
	}
	if err := a.demand(ctx, ask, can); err != nil {
		return nil, err
	}
	if g.Policy.Check != nil {
		if err := g.Policy.Check(ctx, a); err != nil {
			return nil, err
		}
	}
	target := ""
	var err error
	if a.Method == "DELETE" { // the name is gone afterwards
		if target, err = g.target(ctx, a); err != nil {
			return nil, err
		}
	}
	if a.Reply, err = g.Router.Do(ctx, a.Request); err != nil {
		return nil, err
	}
	var made struct {
		ID string `json:"id"`
	}
	body, isText := a.Reply.Body.(string)
	raw := []byte(body)
	if !isText {
		if raw, err = json.Marshal(a.Reply.Body); err != nil {
			return nil, err
		}
		json.Unmarshal(raw, &made)
	}
	if a.ID == "" {
		a.ID = made.ID
	}
	if a.Reply.Undo {
		a.Reply = g.hide(a.Path, a.Person, a.Reply)
		return nil, nil
	}
	if g.Policy.Settle != nil {
		if err := g.Policy.Settle(ctx, a); err != nil {
			return nil, err
		}
	}
	if target == "" {
		if target, err = g.target(ctx, a); err != nil {
			return nil, err
		}
	}
	if label != "" {
		entry := Entry{Action: label, Event: rule.Event, Target: target}
		if g.Policy.Detail != nil {
			if entry.Detail, err = g.Policy.Detail(ctx, a); err != nil {
				return nil, err
			}
		}
		if a.Approver != nil {
			entry.ApprovedBy = a.Approver.Name
		}
		if err := g.Log(ctx, a.Person, entry); err != nil {
			return nil, err
		}
	}
	event := &Event{Type: rule.Event, Target: target, User: config.Option{ID: a.Person.ID, Label: a.Person.Name}, Path: a.Path, Data: raw}
	a.Reply = g.hide(a.Path, a.Person, a.Reply)
	if a.Key != "" {
		if raw, err = json.Marshal(a.Reply.Body); err != nil {
			return nil, err
		}
		if _, err := g.DB.Exec(ctx, "INSERT INTO requests(key,user_id,route,status,body,at) VALUES (?,?,?,?,?,?)", a.Key, a.Person.ID, route, a.Reply.Status, string(raw), time.Now().UnixMilli()); err != nil {
			return nil, err
		}
		if rand.IntN(50) == 0 {
			if _, err := g.DB.Exec(ctx, "DELETE FROM requests WHERE at<?", time.Now().AddDate(0, 0, -3).UnixMilli()); err != nil {
				return nil, err
			}
		}
	}
	if rule.Event == "" {
		event = nil
	}
	return event, nil
}

// replay answers a request that was carried out before, for example when the connection broke before the answer came.
func (g *Guard) replay(ctx context.Context, a *Action, route string) (bool, error) {
	if !isKey.MatchString(a.Key) {
		return false, kernel.Invalid("Mã yêu cầu không hợp lệ.")
	}
	done, err := database.One[struct {
		UserID string  `json:"user_id"`
		Route  string  `json:"route"`
		Status *int    `json:"status"`
		Body   *string `json:"body"`
	}](ctx, g.DB, "SELECT user_id,route,status,body FROM requests WHERE key=?", a.Key)
	if done == nil || err != nil {
		return false, err
	}
	if done.UserID != a.Person.ID || done.Route != route {
		return false, kernel.Invalid("Mã yêu cầu đã được dùng.")
	}
	if done.Body == nil || done.Status == nil {
		return false, kernel.Refuse(kernel.KindConflict, "Yêu cầu này đã được lưu. Tải lại trang để xem.")
	}
	a.Reply = router.Response{Status: *done.Status, Body: json.RawMessage(*done.Body)}
	return true, nil
}

func (g *Guard) target(ctx context.Context, a *Action) (string, error) {
	for _, t := range g.Policy.Targets {
		if rest, ok := strings.CutPrefix(a.Path, "/api/"+t.Prefix); ok && (rest == "" || rest[0] == '/') {
			name, err := database.One[string](ctx, g.DB, "SELECT "+t.Column+" FROM "+t.Table+" WHERE id=?", a.ID)
			if name == nil {
				return "", err
			}
			return *name, nil
		}
	}
	return "", nil
}

// hide takes cost and profit out of an answer for people who may not see them, so they never leave the server.
func (g *Guard) hide(path string, person *config.Person, res router.Response) router.Response {
	if May(person, "cost") || res.Type != "" {
		return res
	}
	raw, err := json.Marshal(res.Body)
	if err != nil {
		slog.Error("answer cannot be sent", "path", path, "error", err)
		return router.Response{Status: 500, Body: router.ErrorReply{Error: "Có lỗi xảy ra, hãy thử lại."}}
	}
	var body any
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	if err := d.Decode(&body); err != nil {
		return router.Response{Status: 500, Body: router.ErrorReply{Error: "Có lỗi xảy ra, hãy thử lại."}}
	}
	g.strip(body, strings.HasPrefix(path, "/api/shipments"))
	res.Body = body
	return res
}

// valued are the warehouse documents whose total is what the goods cost.
var valued = map[string]bool{"issue": true, "transfer": true, "count": true}

// strip leaves the cost of a parcel alone: that is what the carrier asks, not what the goods cost.
func (g *Guard) strip(v any, parcel bool) {
	switch v := v.(type) {
	case []any:
		for _, x := range v {
			g.strip(x, parcel)
		}
	case map[string]any:
		if kind, _ := v["type"].(string); valued[kind] && slices.Contains(g.Policy.Secret, "unit_cost") {
			delete(v, "total")
			delete(v, "subtotal")
		}
		for key, x := range v {
			if !parcel && slices.Contains(g.Policy.Secret, key) {
				delete(v, key)
				continue
			}
			g.strip(x, key == "shipments" || key == "shipping" || key == "rows" && parcel)
		}
	}
}
