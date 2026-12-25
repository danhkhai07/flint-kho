// Package access decides who may do what: accounts, roles, approval by a manager, the log, and requests that are
// sent twice. A product describes its permissions and rules in a Policy.
package access

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/database"
	"flintsoftware.vn/flint-kho/internal/platform/password"
	"flintsoftware.vn/flint-kho/internal/platform/session"
	"flintsoftware.vn/flint-kho/internal/platform/settings"
)

var Migrations = []database.Migration{database.SQL(`
	CREATE TABLE IF NOT EXISTS users (id TEXT PRIMARY KEY, username TEXT NOT NULL UNIQUE COLLATE NOCASE, name TEXT NOT NULL, role TEXT NOT NULL,
		verifier TEXT NOT NULL DEFAULT '', active INTEGER NOT NULL DEFAULT 1, created_at TEXT NOT NULL, last_login TEXT);
	CREATE TABLE IF NOT EXISTS requests (key TEXT PRIMARY KEY, user_id TEXT NOT NULL, route TEXT NOT NULL, status INTEGER, body TEXT, at INTEGER NOT NULL);
	CREATE TABLE IF NOT EXISTS audit (id INTEGER PRIMARY KEY AUTOINCREMENT, at TEXT NOT NULL, user_id TEXT NOT NULL, user_name TEXT NOT NULL, action TEXT NOT NULL,
		event TEXT NOT NULL DEFAULT '', target TEXT NOT NULL DEFAULT '', detail TEXT NOT NULL DEFAULT '', approved_by TEXT NOT NULL DEFAULT '');
	CREATE INDEX IF NOT EXISTS audit_at ON audit(at DESC);`)}

const Owner = "owner"

// Anyone is a rule for pages that everyone who is signed in may use.
const Anyone = "*"

// May reports whether someone has what a rule asks for: "sell|money" is either, "stock&cost" is both.
func May(p *config.Person, rule string) bool {
	if p.Role == Owner || rule == Anyone {
		return true
	}
	for _, way := range strings.Split(rule, "|") {
		if !slices.ContainsFunc(strings.Split(way, "&"), func(perm string) bool { return !slices.Contains(p.Can, perm) }) {
			return true
		}
	}
	return false
}

type User struct {
	ID        string  `json:"id"`
	Username  string  `json:"username"`
	Name      string  `json:"name"`
	Role      string  `json:"role"`
	Active    bool    `json:"active"`
	CreatedAt string  `json:"created_at"`
	LastLogin *string `json:"last_login"`
}
type account struct {
	User
	Verifier string `json:"verifier"`
}
type UserInput struct {
	Username *string `json:"username,omitempty"`
	Name     *string `json:"name,omitempty"`
	Role     *string `json:"role,omitempty"`
	Active   *bool   `json:"active,omitempty"`
	Password string  `json:"password,omitempty"`
}
type UsersView struct {
	Roles       []config.Role   `json:"roles"`
	Permissions []config.Option `json:"permissions"`
	Users       []User          `json:"users"`
}
type RoleInput struct {
	ID          string     `json:"id"`
	Label       string     `json:"label"`
	Can         []string   `json:"can"`
	MaxDiscount kernel.Num `json:"maxDiscount"`
}
type RolesInput struct {
	Roles []RoleInput `json:"roles"`
}

type Service struct {
	DB       *database.DB
	Live     *config.Live
	Settings *settings.Service
	Policy   *Policy
	Demo     bool // the people of the demo have no passwords
	tries    tries
}

const userColumns = "id,username,name,role,active,created_at,last_login"

func (s *Service) account(ctx context.Context, where string, args ...any) (*account, error) {
	return database.One[account](ctx, s.DB, "SELECT "+userColumns+",verifier FROM users WHERE "+where, args...)
}

// DeriveRoles is run whenever the configuration changes: the owner comes first and cannot be changed.
func (s *Service) DeriveRoles(_ context.Context, c *config.Config) error {
	list := c.Roles
	if len(list) == 0 {
		list = s.Policy.Roles
	}
	out := []config.Role{s.Policy.Roles[0]}
	for _, r := range list {
		if r.ID != Owner {
			r.Can = slices.DeleteFunc(slices.Clone(r.Can), func(p string) bool { return !s.Policy.knows(p) })
			out = append(out, r)
		}
	}
	c.Roles = out
	return nil
}

func role(c *config.Config, id string) *config.Role {
	if i := slices.IndexFunc(c.Roles, func(r config.Role) bool { return r.ID == id }); i >= 0 {
		return &c.Roles[i]
	}
	return nil
}

// Person adds to someone what their role allows. A role that does not exist gives nil.
func (s *Service) Person(id, name, username, roleID string) *config.Person {
	r := role(s.Live.Get(), roleID)
	if r == nil {
		return nil
	}
	can := r.Can
	if can == nil {
		can = []string{}
	}
	return &config.Person{ID: id, Name: name, Username: username, Role: r.ID, Can: can, MaxDiscount: r.MaxDiscount}
}

// Find returns an account that may sign in, or nil.
func (s *Service) Find(ctx context.Context, id string) (*config.Person, error) {
	u, err := s.account(ctx, "id=? AND active=1", id)
	if u == nil {
		return nil, err
	}
	return s.Person(u.ID, u.Name, u.Username, u.Role), nil
}

// Remember keeps the people who come in through another web app, so that work can be given to them.
func (s *Service) Remember(ctx context.Context, p *config.Person) error {
	known, err := database.Exists(ctx, s.DB, "SELECT 1 FROM users WHERE id=? AND name=? AND role=?", p.ID, p.Name, p.Role)
	if known || err != nil {
		return err
	}
	return s.DB.Tx(ctx, func(ctx context.Context) error {
		if _, err := s.DB.Exec(ctx, "INSERT INTO users(id,username,name,role,created_at) VALUES (?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name, role=excluded.role", p.ID, "host-"+p.ID, p.Name, p.Role, kernel.Now()); err != nil {
			return err
		}
		_, err := s.Settings.Refresh(ctx)
		return err
	})
}

// tries slows down guessing: for a name at one address, and for everything that comes from one address.
type tries struct {
	mu    sync.Mutex
	known map[string]try
}
type try struct {
	n         int
	until, at time.Time
}

const (
	nameTries    = 5  // wrong passwords for one name before it has to wait
	addressTries = 30 // and for all names together; a whole shop may share one address
)

func (t *tries) wait(keys ...string) (longest time.Duration) {
	for _, key := range keys {
		longest = max(longest, time.Until(t.known[key].until))
	}
	return longest
}

// wrong makes the next try wait longer each time, up to the given number of seconds.
func (t *tries) wrong(key string, free int, most float64) {
	if len(t.known) > 5000 || t.known == nil { // forget what is old, never what is still being guessed
		fresh := map[string]try{}
		for k, v := range t.known {
			if time.Since(v.at) < time.Hour {
				fresh[k] = v
			}
		}
		t.known = fresh
	}
	v := t.known[key]
	if time.Since(v.at) > time.Hour {
		v.n = 0
	}
	v.at = time.Now()
	if v.n++; v.n >= free {
		v.until = v.at.Add(time.Duration(min(most, math.Pow(2, float64(v.n-free))*10)) * time.Second)
	}
	t.known[key] = v
}

// network is the address itself, or the part of an IPv6 address that one household gets.
func network(address string) string {
	if ip, err := netip.ParseAddr(address); err == nil && ip.Is6() && !ip.Is4In6() {
		if p, err := ip.Prefix(64); err == nil {
			return p.String()
		}
	}
	return address
}

func (s *Service) CheckPassword(ctx context.Context, username, typed, address string) (*account, error) {
	s.tries.mu.Lock() // one at a time: checking a password takes memory and time on purpose
	defer s.tries.mu.Unlock()
	username = strings.TrimSpace(username) // or a space more would be a name with new tries
	from := network(address)
	key, all := strings.ToLower(username)+"|"+from, "|"+from
	if wait := s.tries.wait(key, all); wait > 0 {
		return nil, kernel.Refuse(kernel.KindTooMany, "Sai nhiều lần, thử lại sau %.0f giây.", math.Ceil(wait.Seconds()))
	}
	u, err := s.account(ctx, "username=? AND active=1", username)
	if err != nil {
		return nil, err
	}
	good := u != nil
	if !s.Demo {
		stored := ""
		if u != nil {
			stored = u.Verifier
		}
		good = password.Verify(typed, stored)
	}
	if good {
		delete(s.tries.known, key)
		return u, nil
	}
	s.tries.wrong(key, nameTries, 900)
	s.tries.wrong(all, addressTries, 60)
	return nil, kernel.Refuse(kernel.KindUnauthorized, "Tên đăng nhập hoặc mật khẩu không đúng.")
}

func (s *Service) SignIn(ctx context.Context, username, typed, address string) (*config.Person, error) {
	u, err := s.CheckPassword(ctx, username, typed, address)
	if err != nil {
		return nil, err
	}
	if !s.Demo && password.Outdated(u.Verifier) { // only now is the password known, so only now can it be stored better
		if u.Verifier, err = password.Hash(typed); err != nil {
			return nil, err
		}
	}
	_, err = s.DB.Exec(ctx, "UPDATE users SET last_login=?, verifier=? WHERE id=?", kernel.Now(), u.Verifier, u.ID)
	return s.Person(u.ID, u.Name, u.Username, u.Role), err
}

var isUsername = regexp.MustCompile(`^[\w.@-]{3,60}$`)

// SaveUser adds an account or changes one. actor is nil when the program itself does it.
func (s *Service) SaveUser(ctx context.Context, id string, in UserInput, actor *config.Person) (string, error) {
	err := s.DB.Tx(ctx, func(ctx context.Context) error {
		u, isNew := &account{User: User{Active: true, CreatedAt: kernel.Now()}}, id == ""
		if !isNew {
			var err error
			if u, err = s.account(ctx, "id=?", id); err != nil {
				return err
			}
			if u == nil {
				return kernel.NotFound("")
			}
		}
		old := *u
		for field, value := range map[*string]*string{&u.Username: in.Username, &u.Name: in.Name, &u.Role: in.Role} {
			if value != nil {
				*field = strings.TrimSpace(*value)
			}
		}
		if in.Active != nil {
			u.Active = *in.Active
		}
		switch {
		case !isUsername.MatchString(u.Username):
			return kernel.Invalid("Tên đăng nhập từ 3 ký tự, chỉ gồm chữ không dấu, số và . _ - @")
		case u.Name == "" || utf8.RuneCountInString(u.Name) > 60:
			return kernel.Invalid("Nhập tên nhân viên.")
		case role(s.Live.Get(), u.Role) == nil:
			return kernel.Invalid("Chọn vai trò.")
		case actor != nil && actor.Role != Owner && (u.Role == Owner || old.Role == Owner):
			return kernel.Refuse(kernel.KindForbidden, "Chỉ chủ %[1]s sửa được tài khoản chủ %[1]s.", s.Policy.place())
		}
		taken, err := database.Exists(ctx, s.DB, "SELECT 1 FROM users WHERE username=? AND id<>?", u.Username, id)
		if err != nil {
			return err
		}
		if taken {
			return kernel.Invalid("Tên đăng nhập đã có người dùng.")
		}
		if old.Role == Owner && old.Active && (u.Role != Owner || !u.Active) {
			another, err := database.Exists(ctx, s.DB, "SELECT 1 FROM users WHERE role='owner' AND active=1 AND id<>?", id)
			if err != nil {
				return err
			}
			if !another {
				return kernel.Invalid("Phải còn ít nhất một chủ %s.", s.Policy.place())
			}
		}
		if in.Password != "" || !s.Demo && u.Verifier == "" {
			if n := utf8.RuneCountInString(in.Password); n < 8 || n > 200 {
				return kernel.Invalid("Mật khẩu từ 8 ký tự.")
			}
			if !s.Demo {
				if u.Verifier, err = password.Hash(in.Password); err != nil {
					return err
				}
			}
		}
		if isNew {
			id = kernel.NewID()
			_, err = s.DB.Exec(ctx, "INSERT INTO users(username,name,role,active,verifier,id,created_at) VALUES (?,?,?,?,?,?,?)", u.Username, u.Name, u.Role, u.Active, u.Verifier, id, u.CreatedAt)
		} else {
			_, err = s.DB.Exec(ctx, "UPDATE users SET username=?,name=?,role=?,active=?,verifier=? WHERE id=?", u.Username, u.Name, u.Role, u.Active, u.Verifier, id)
		}
		if err != nil {
			return err
		}
		if !isNew && (in.Password != "" || !u.Active) && !s.Demo { // their devices must sign in again
			if _, err := s.DB.Exec(ctx, "DELETE FROM sessions WHERE user_id=?", id); err != nil {
				return err
			}
		}
		_, err = s.Settings.Refresh(ctx)
		return err
	})
	return id, err
}

func (s *Service) Users(ctx context.Context) (*UsersView, error) {
	users, err := database.All[User](ctx, s.DB, "SELECT "+userColumns+" FROM users ORDER BY active DESC, created_at")
	return &UsersView{Roles: s.Live.Get().Roles, Permissions: s.Policy.Permissions, Users: users}, err
}

func (s *Service) SaveRoles(ctx context.Context, in RolesInput) error {
	if in.Roles == nil || len(in.Roles) > 20 {
		return kernel.Invalid("Dữ liệu không hợp lệ.")
	}
	list, ids := []config.Role{}, []string{}
	for _, r := range in.Roles {
		if r.ID == Owner {
			continue
		}
		discount, ok := r.MaxDiscount.Within(0, 100)
		label := strings.TrimSpace(r.Label)
		if !ok || !r.MaxDiscount.Filled() || label == "" || utf8.RuneCountInString(r.Label) > 60 {
			return kernel.Invalid("Vai trò cần có tên và mức giảm từ 0 đến 100%%.")
		}
		can := []string{}
		for _, p := range s.Policy.Permissions { // managing accounts stays with the owner
			if p.ID != "users" && slices.Contains(r.Can, p.ID) {
				can = append(can, p.ID)
			}
		}
		id := settings.ID(r.ID)
		list, ids = append(list, config.Role{ID: id, Label: label, Can: can, MaxDiscount: discount}), append(ids, id)
	}
	return s.DB.Tx(ctx, func(ctx context.Context) error {
		kept, _ := json.Marshal(ids)
		lost, err := database.One[string](ctx, s.DB, "SELECT name FROM users WHERE role<>'owner' AND role NOT IN (SELECT value FROM json_each(?))", string(kept))
		if err != nil {
			return err
		}
		if lost != nil {
			return kernel.Invalid("%s đang giữ vai trò bị xóa.", *lost)
		}
		if err := s.Settings.Put(ctx, "roles", list); err != nil {
			return err
		}
		_, err = s.Settings.Refresh(ctx)
		return err
	})
}

// NeedsSetup is true until there is an account that somebody can sign in with. People who came along with sample data
// or from another web app have no password.
func (s *Service) NeedsSetup(ctx context.Context) (bool, error) {
	used, err := database.Exists(ctx, s.DB, "SELECT 1 FROM users WHERE verifier<>''")
	return !used, err
}

type SetupInput struct {
	Code     string `json:"code"`
	Shop     string `json:"shop"`
	Name     string `json:"name"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// Setup makes the owner's account and names the shop.
func (s *Service) Setup(ctx context.Context, in SetupInput) (person *config.Person, err error) {
	err = s.DB.Tx(ctx, func(ctx context.Context) error {
		needed, err := s.NeedsSetup(ctx)
		if err != nil {
			return err
		}
		if !needed {
			place := []rune(s.Policy.place())
			return kernel.Invalid("%s%s đã được thiết lập.", strings.ToUpper(string(place[:1])), string(place[1:]))
		}
		owner := Owner
		id, err := s.SaveUser(ctx, "", UserInput{Username: &in.Username, Name: &in.Name, Password: in.Password, Role: &owner}, nil)
		if err != nil {
			return err
		}
		if shop := strings.TrimSpace(in.Shop); shop != "" {
			brand, _ := json.Marshal(map[string]string{"name": kernel.Clip(shop, 60)})
			company, _ := json.Marshal(map[string]string{"name": kernel.Clip(shop, 160)})
			if _, err := s.Settings.Save(ctx, map[string]json.RawMessage{"brand": brand, "company": company}); err != nil {
				return err
			}
		}
		if person, err = s.Find(ctx, id); err != nil {
			return err
		}
		return s.Log(ctx, person, Entry{Action: "Thiết lập " + s.Policy.place(), Event: "setup"})
	})
	return person, err
}

func (s *Service) ChangePassword(ctx context.Context, person *config.Person, current, next, address string) error {
	if _, err := s.CheckPassword(ctx, person.Username, current, address); err != nil {
		if e := kernel.AsError(err); e != nil && e.Kind == kernel.KindUnauthorized { // "unauthorized" would mean signed out
			return kernel.Invalid("Mật khẩu hiện tại không đúng.")
		}
		return err
	}
	return s.DB.Tx(ctx, func(ctx context.Context) error {
		if len(next) == 0 {
			return kernel.Invalid("Mật khẩu từ 8 ký tự.")
		}
		if _, err := s.SaveUser(ctx, person.ID, UserInput{Password: next}, nil); err != nil {
			return err
		}
		return s.Log(ctx, person, Entry{Action: "Đổi mật khẩu", Event: "user.changed", Target: person.Name})
	})
}

// ResetPassword is for someone at the server itself, when a password is lost.
func (s *Service) ResetPassword(ctx context.Context, username string) (name, fresh string, err error) {
	err = s.DB.Tx(ctx, func(ctx context.Context) error {
		u, err := s.account(ctx, "username=?", username)
		if err != nil {
			return err
		}
		if u == nil {
			return kernel.NotFound("tài khoản " + username)
		}
		name, fresh = u.Name, session.Random(8)
		active := true
		if _, err := s.SaveUser(ctx, u.ID, UserInput{Password: fresh, Active: &active}, nil); err != nil {
			return err
		}
		return s.Log(ctx, &config.Person{ID: "admin", Name: "Máy chủ"}, Entry{Action: "Đặt lại mật khẩu", Event: "user.changed", Target: u.Name})
	})
	return name, fresh, err
}

// DemoPeople gives the demo one person per role, so that a visitor can look at the shop as each of them.
func (s *Service) DemoPeople(ctx context.Context) error {
	return s.DB.Tx(ctx, func(ctx context.Context) error {
		used, err := database.Exists(ctx, s.DB, "SELECT 1 FROM users")
		if err != nil || used {
			return err
		}
		people, taken := s.Live.Get().Demo.Users, map[string]bool{}
		if len(people) == 0 {
			for _, r := range s.Policy.Roles {
				people = append(people, [3]string{r.ID, r.Label, r.ID})
			}
		}
		for i, p := range people {
			id := "demo-" + p[2]
			if taken[p[2]] {
				id = "demo-" + p[0]
			}
			taken[p[2]] = true
			at := kernel.Stamp(time.Now().Add(time.Duration(i) * time.Millisecond))
			if _, err := s.DB.Exec(ctx, "INSERT INTO users(id,username,name,role,created_at) VALUES (?,?,?,?,?)", id, p[0], p[1], p[2], at); err != nil {
				return err
			}
		}
		_, err = s.Settings.Refresh(ctx)
		return err
	})
}

// KeepDemoPeople turns the people of the sample data into ordinary accounts without a password, so that work given to
// them keeps its name. Nobody can sign in as them until the owner gives them a password.
func (s *Service) KeepDemoPeople(ctx context.Context) error {
	_, err := s.DB.Exec(ctx, "UPDATE users SET username='mau.'||username, active=(role<>'owner') WHERE id LIKE 'demo-%' AND verifier=''")
	return err
}

func (s *Service) DemoPerson(ctx context.Context, roleID string) (*config.Person, error) {
	if role(s.Live.Get(), roleID) == nil {
		roleID = Owner
	}
	p, err := s.Find(ctx, "demo-"+roleID)
	if p == nil && err == nil {
		p, err = s.Find(ctx, "demo-"+Owner)
	}
	if p == nil && err == nil {
		err = errors.New("the demo has no people")
	}
	return p, err
}
