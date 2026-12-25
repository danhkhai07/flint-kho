package web

import (
	"fmt"
	"math"
	"sync"
	"time"

	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/password"
	"flintsoftware.vn/flint-kho/internal/platform/router"
	"flintsoftware.vn/flint-kho/internal/platform/session"
)

// SharedPassword is one password for the whole shop. Without a verifier everyone who can reach the server may use it.
type SharedPassword struct {
	sessions   session.Store
	verifier   string
	mu         sync.Mutex // one try at a time, so that many at once do not get around the waiting time
	failures   int
	lockedTill time.Time
}

func NewSharedPassword(sessions session.Store, verifier string) (*SharedPassword, error) {
	if verifier != "" && !password.Valid(verifier) {
		return nil, fmt.Errorf("the password verifier is broken: make a new one with \"flint password\"")
	}
	return &SharedPassword{sessions: sessions, verifier: verifier}, nil
}

func (g *SharedPassword) Enter(v *Visit) (*config.Person, config.Auth, error) {
	if g.verifier == "" {
		return nil, config.Auth{Mode: config.Open, SignedIn: true}, nil
	}
	found, err := g.sessions.Find(v.R.Context(), v.Token())
	return nil, config.Auth{Mode: config.Password, SignedIn: found != nil}, err
}

func (g *SharedPassword) Handle(v *Visit, _ *config.Person, _ config.Auth) (router.Response, bool, error) {
	if v.Method != "POST" || v.Path != "/api/login" {
		return router.Response{}, false, nil
	}
	var in struct {
		Password string `json:"password"`
	}
	if err := v.Decode(&in); err != nil {
		return router.Response{}, true, err
	}
	return router.Response{Status: 200, Body: router.Done}, true, g.signIn(v, in.Password)
}

func (g *SharedPassword) signIn(v *Visit, typed string) error {
	if g.verifier == "" {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if wait := time.Until(g.lockedTill); wait > 0 {
		return kernel.Refuse(kernel.KindTooMany, "Sai nhiều lần, thử lại sau %.0f giây.", math.Ceil(wait.Seconds()))
	}
	if !password.Verify(typed, g.verifier) {
		if g.failures++; g.failures >= 5 {
			g.lockedTill = time.Now().Add(time.Duration(min(60, math.Pow(2, float64(g.failures-5)))) * time.Second)
		}
		return kernel.Refuse(kernel.KindUnauthorized, "Mật khẩu không đúng.")
	}
	g.failures = 0
	token, err := g.sessions.Start(v.R.Context(), "")
	if err == nil {
		v.Keep(token)
	}
	return err
}
