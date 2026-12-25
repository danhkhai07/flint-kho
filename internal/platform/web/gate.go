package web

import (
	"net"
	"net/http"
	"net/url"
	"strings"

	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/router"
	"flintsoftware.vn/flint-kho/internal/platform/session"
)

// Gate is a way of signing in.
type Gate interface {
	// Enter finds out who is asking. In shops with one password the person stays nil.
	Enter(v *Visit) (*config.Person, config.Auth, error)
	// Handle answers requests that are about signing in itself; ok is false for all others.
	Handle(v *Visit, person *config.Person, auth config.Auth) (res router.Response, ok bool, err error)
}

// Visit is one request on its way in.
type Visit struct {
	*router.Request
	W          http.ResponseWriter
	R          *http.Request
	base       string
	cookie     string
	trustProxy bool
}

func (v *Visit) Token() string {
	c, err := v.R.Cookie(v.cookie)
	if err != nil {
		return ""
	}
	return c.Value
}

// Keep gives the browser its token. An empty one makes it forget.
func (v *Visit) Keep(token string) {
	age := int(session.Life.Seconds())
	if token == "" {
		age = -1
	}
	// People on plain http in a shop's own network must be able to sign in too: Secure only where the page came over https.
	proto, _, _ := strings.Cut(v.R.Header.Get("X-Forwarded-Proto"), ",")
	http.SetCookie(v.W, &http.Cookie{Name: v.cookie, Value: token, Path: v.base + "/", MaxAge: age, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: v.R.TLS != nil || strings.TrimSpace(proto) == "https"})
}

// SameSite tells writes of the app's own pages from those sent by another site. Programs that are not browsers send neither of the two headers.
func (v *Visit) SameSite() bool {
	if from := v.R.Header.Get("Sec-Fetch-Site"); from == "cross-site" || from == "same-site" {
		return false
	}
	origin := v.R.Header.Get("Origin")
	if origin == "" {
		return true
	}
	host := v.R.Host
	if named, _, _ := strings.Cut(v.R.Header.Get("X-Forwarded-Host"), ","); v.trustProxy && named != "" {
		host = strings.TrimSpace(named)
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host != "" && u.Host == host
}

// address is the visitor's. A proxy adds it at the end; whatever stands before it was sent by the visitor and may be a lie.
func (v *Visit) address() string {
	if v.trustProxy {
		list := strings.Split(v.R.Header.Get("X-Forwarded-For"), ",")
		if last := strings.TrimSpace(list[len(list)-1]); last != "" {
			return last
		}
	}
	host, _, _ := net.SplitHostPort(v.R.RemoteAddr)
	return host
}
