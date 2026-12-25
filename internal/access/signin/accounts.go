// Package signin lets people in on the web server: with an account of their own, through the web app around this
// one, or as the visitors of a demo.
package signin

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"path"
	"strings"
	"sync"

	"flintsoftware.vn/flint-kho/internal/access"
	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/backup"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/router"
	"flintsoftware.vn/flint-kho/internal/platform/session"
	"flintsoftware.vn/flint-kho/internal/platform/web"
)

// Accounts gives everyone a name and a password. The first person to open a new shop makes the owner's account, with
// the code that the server printed when it started.
type Accounts struct {
	*access.Service
	Sessions session.Store
	Backups  *backup.Service // only for the owner; may be nil
	Host     *Host           // when the web app around this one signs people in

	Opened func() // called once the owner's account is made; may be nil

	mu    sync.Mutex
	code  string
	tries int
}

const maxTries = 20

// Prepare returns the code for a shop without an owner, or nothing.
func (g *Accounts) Prepare(needsSetup bool) string {
	if needsSetup {
		g.code = session.Random(4)
	}
	return g.code
}
func (g *Accounts) setup() bool { g.mu.Lock(); defer g.mu.Unlock(); return g.code != "" }

func (g *Accounts) Enter(v *web.Visit) (*config.Person, config.Auth, error) {
	ctx, auth := v.R.Context(), config.Auth{Mode: config.Own, Setup: g.setup(), Backups: g.Backups != nil && g.Backups.Dir != ""}
	var person *config.Person
	var err error
	switch {
	case g.Host != nil:
		auth.Mode, auth.Setup = config.Host, false
		if person, err = g.Host.person(g.Service, v); person != nil && g.Host.Remember {
			err = g.Remember(ctx, person)
		}
	case g.Demo:
		auth.Mode, auth.Backups = config.DemoMode, false
		person, err = g.DemoPerson(ctx, v.DemoRole)
	default:
		var found *session.Session
		if found, err = g.Sessions.Find(ctx, v.Token()); found == nil || err != nil {
			break
		}
		if person, err = g.Find(ctx, found.UserID); person == nil || err != nil {
			break
		}
		var again bool
		if again, err = g.Sessions.Renew(ctx, found); again {
			v.Keep(v.Token())
		}
	}
	auth.SignedIn = person != nil
	return person, auth, err
}

func (g *Accounts) Handle(v *web.Visit, person *config.Person, auth config.Auth) (router.Response, bool, error) {
	done := router.Response{Status: 200, Body: router.Done}
	if auth.Mode == config.Own && v.Method == "POST" {
		switch v.Path {
		case "/api/setup":
			var in access.SetupInput
			if err := v.Decode(&in); err != nil {
				return done, true, err
			}
			p, err := g.open(v, in)
			if err != nil {
				return done, true, err
			}
			return router.Response{Status: 201, Body: router.Done}, true, g.start(v, p.ID)
		case "/api/login":
			var in struct {
				Username string `json:"username"`
				Password string `json:"password"`
			}
			if err := v.Decode(&in); err != nil {
				return done, true, err
			}
			p, err := g.SignIn(v.R.Context(), in.Username, in.Password, v.Address)
			if err != nil {
				return done, true, err
			}
			return done, true, g.start(v, p.ID)
		case "/api/logout":
			token := v.Token()
			v.Keep("")
			return done, true, g.Sessions.End(v.R.Context(), token)
		case "/api/me/password":
			if person == nil {
				return done, false, nil
			}
			var in struct {
				Current  string `json:"current"`
				Password string `json:"password"`
			}
			if err := v.Decode(&in); err != nil {
				return done, true, err
			}
			if err := g.ChangePassword(v.R.Context(), person, in.Current, in.Password, v.Address); err != nil {
				return done, true, err
			}
			return done, true, g.start(v, person.ID) // changing it signed out every device, this one too
		}
	}
	if strings.HasPrefix(v.Path, "/api/backups") && auth.Backups && person != nil && person.Role == access.Owner {
		return g.backups(v, person)
	}
	return router.Response{}, false, nil
}

func (g *Accounts) start(v *web.Visit, id string) error {
	token, err := g.Sessions.Start(v.R.Context(), id)
	if err == nil {
		v.Keep(token)
	}
	return err
}

func (g *Accounts) open(v *web.Visit, in access.SetupInput) (*config.Person, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.code == "" {
		return nil, kernel.NotFound("")
	}
	if g.tries > maxTries {
		return nil, kernel.Refuse(kernel.KindTooMany, "Sai mã quá nhiều lần, khởi động lại máy chủ để lấy mã mới.")
	}
	if subtle.ConstantTimeCompare([]byte(strings.ToLower(strings.TrimSpace(in.Code))), []byte(g.code)) != 1 {
		g.tries++
		return nil, kernel.Refuse(kernel.KindForbidden, "Mã thiết lập không đúng. Mã được in khi cài đặt và trong nhật ký của máy chủ.")
	}
	p, err := g.Setup(v.R.Context(), in)
	if err == nil {
		if g.code = ""; g.Opened != nil {
			g.Opened()
		}
	}
	return p, err
}

func (g *Accounts) backups(v *web.Visit, person *config.Person) (router.Response, bool, error) {
	fail := func(err error) (router.Response, bool, error) { return router.Response{}, true, err }
	status := 200
	switch {
	case v.Path == "/api/backups" && v.Method == "POST":
		name, err := g.Backups.Make(v.R.Context())
		if err != nil {
			return fail(err)
		}
		go func() { // to another machine, which may take long
			if err := g.Backups.Deliver(context.WithoutCancel(v.R.Context()), name); err != nil {
				slog.Error("backup", "error", err)
			}
		}()
		if err := g.Log(v.R.Context(), person, access.Entry{Action: "Sao lưu dữ liệu", Event: "backup", Target: name}); err != nil {
			return fail(err)
		}
		status = 201
	case v.Path == "/api/backups" && v.Method == "GET":
	case v.Method == "GET":
		file := g.Backups.Path(path.Base(v.Path))
		if file == "" {
			return fail(kernel.NotFound(""))
		}
		if err := g.Log(v.R.Context(), person, access.Entry{Action: "Tải bản sao lưu", Event: "backup", Target: path.Base(file)}); err != nil {
			return fail(err)
		}
		return router.Response{Status: 200, File: file, Type: "application/octet-stream", Filename: path.Base(file)}, true, nil
	default:
		return fail(kernel.NotFound(""))
	}
	list, err := g.Backups.List()
	return router.Response{Status: status, Body: list}, true, err
}
