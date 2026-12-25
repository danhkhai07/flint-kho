package config

import (
	"bytes"
	"html"
	"slices"
)

// App is what the web app asks for first. Before signing in it holds only what the login page shows.
type App struct {
	*Config
	Demo    DemoFlags `json:"demo"`
	Roles   []Option  `json:"roles"`
	Auth    Auth      `json:"auth"`
	User    *Person   `json:"user"`
	Backups bool      `json:"backups"`
	Staff   []string  `json:"staff"`  // sellers without an account, the part of salespeople that can be edited
	People  []Carer   `json:"people"` // who can be given a customer
	SeesAll bool      `json:"seesAll"`
	Version string    `json:"version"`
}
type DemoFlags struct {
	Enabled bool `json:"enabled"`
	Local   bool `json:"local"`
}
type Auth struct {
	Mode     AuthMode `json:"mode"`
	SignedIn bool     `json:"signedIn"`
	Setup    bool     `json:"setup"` // the shop has no owner yet
	Backups  bool     `json:"-"`     // see App
}

// AuthMode is how people get in: everyone, one password for the shop, an account each, the sign-in of the
// web app around this one, or the demo.
type AuthMode string

const (
	Open     AuthMode = "open"
	Password AuthMode = "password"
	Own      AuthMode = "own"
	Host     AuthMode = "host"
	DemoMode AuthMode = "demo"
)

var AuthModes = []AuthMode{Open, Password, Own, Host, DemoMode}

// Person is someone who has signed in, with what their role allows.
type Person struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Username    string   `json:"username"`
	Role        string   `json:"role"`
	Can         []string `json:"can"`
	MaxDiscount float64  `json:"maxDiscount"`
}

// Version is set when a release is built.
var Version = "dev"

// For makes the reply for one person, or for nobody.
func (c *Config) For(user *Person, auth Auth) App {
	shown := c
	if !auth.SignedIn {
		shown = &Config{Modules: c.Modules, Brand: c.Brand, Labels: c.Labels, Currency: c.Currency}
	} else if user != nil && !slices.Contains(user.Can, "cost") {
		theirs := *c
		theirs.ShowProfit, shown = false, &theirs
	}
	out := App{Config: shown, Demo: DemoFlags{c.Demo.Enabled, c.Demo.Local}, Auth: auth, User: user, Version: Version, Backups: auth.Backups, Roles: []Option{}, Staff: []string{}, People: []Carer{}}
	if user != nil {
		if c.Carers != nil && (slices.Contains(user.Can, "crm") || slices.Contains(user.Can, "sell")) {
			out.People = c.Carers
		}
		out.SeesAll = slices.Contains(user.Can, "crm_all")
	}
	if auth.SignedIn {
		out.Staff = c.Staff
		for _, r := range c.Roles {
			out.Roles = append(out.Roles, Option{r.ID, r.Label})
		}
	}
	return out
}

// BrandPage puts the client's name and colour in the page, which phones use when the app is added to the home screen.
// base is where the app lives on the site, without a slash at the end.
func (c *Config) BrandPage(page []byte, base string) []byte {
	page = bytes.ReplaceAll(page, []byte(`<base href="/"`), []byte(`<base href="`+html.EscapeString(base)+`/"`))
	page = bytes.ReplaceAll(page, []byte("%NAME%"), []byte(html.EscapeString(c.Brand.Name)))
	return bytes.ReplaceAll(page, []byte("%ACCENT%"), []byte(html.EscapeString(c.Brand.Accent)))
}

type Manifest struct {
	Name            string `json:"name"`
	ShortName       string `json:"short_name"`
	Description     string `json:"description,omitempty"`
	Lang            string `json:"lang"`
	StartURL        string `json:"start_url"`
	Scope           string `json:"scope"`
	Display         string `json:"display"`
	BackgroundColor string `json:"background_color"`
	ThemeColor      string `json:"theme_color"`
	Icons           []Icon `json:"icons"`
}
type Icon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose"`
}

func (c *Config) Manifest(base string) Manifest {
	icon := func(src, size, purpose string) Icon { return Icon{base + src, size + "x" + size, "image/png", purpose} }
	return Manifest{Name: c.Brand.Name, ShortName: c.Brand.Name, Description: c.Brand.Tagline, Lang: "vi", StartURL: base + "/", Scope: base + "/", Display: "standalone",
		BackgroundColor: "#ffffff", ThemeColor: c.Brand.Accent,
		Icons: []Icon{icon("/icon-192.png", "192", "any"), icon("/icon-512.png", "512", "any"), icon("/icon-maskable-512.png", "512", "maskable")}}
}
