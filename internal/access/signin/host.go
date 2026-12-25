package signin

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"flintsoftware.vn/flint-kho/internal/access"
	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/web"
)

// Host lets the web app of a client sign people in. It stands in front of this server and adds a header to every
// request it passes on: X-Flint-User: <base64url of {"id","name","role","exp"}>.<hex HMAC-SHA256 of that text>,
// where exp is a moment in seconds. Requests without a good header are strangers.
type Host struct {
	Secret   string
	Remember bool // for products that give work to people
}

func sign(secret, text string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(text))
	return hex.EncodeToString(mac.Sum(nil))
}

func (h *Host) person(s *access.Service, v *web.Visit) (*config.Person, error) {
	text, signature, _ := strings.Cut(v.R.Header.Get("X-Flint-User"), ".")
	if text == "" || !hmac.Equal([]byte(signature), []byte(sign(h.Secret, text))) {
		return nil, nil
	}
	var user struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Role    string `json:"role"`
		Expires int64  `json:"exp"`
	}
	raw, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil || json.Unmarshal(raw, &user) != nil || user.ID == "" || user.Expires < time.Now().Unix() {
		return nil, nil
	}
	p := s.Person(user.ID, user.Name, "", user.Role)
	if p == nil {
		return nil, kernel.Refuse(kernel.KindForbidden, "Vai trò \"%s\" chưa được khai báo.", user.Role)
	}
	return p, nil
}

// Webhook tells another program about every change after it has been saved. It gets a POST with the event as JSON and,
// with a secret, X-Flint-Signature: <hex HMAC-SHA256 of the body>. A sale never waits for it or fails because of it.
type Webhook struct {
	URL, Secret string
	queue       chan access.Event
}

func (w *Webhook) Run(ctx context.Context) func(access.Event) {
	w.queue = make(chan access.Event, 1000)
	client := &http.Client{Timeout: 10 * time.Second}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case e := <-w.queue:
				if err := w.send(ctx, client, e); err != nil {
					slog.Error("the other program was not told", "event", e.Type, "target", e.Target, "error", err)
				}
			}
		}
	}()
	return func(e access.Event) {
		select {
		case w.queue <- e:
		default:
			slog.Error("too many events are waiting, one was dropped", "event", e.Type, "target", e.Target)
		}
	}
}

func (w *Webhook) send(ctx context.Context, client *http.Client, e access.Event) (err error) {
	body, err := json.Marshal(e)
	if err != nil {
		return err
	}
	for wait := time.Second; wait < 10*time.Second; wait *= 3 { // three tries
		req, bad := http.NewRequestWithContext(ctx, "POST", w.URL, bytes.NewReader(body))
		if bad != nil {
			return bad
		}
		req.Header.Set("Content-Type", "application/json")
		if w.Secret != "" {
			req.Header.Set("X-Flint-Signature", sign(w.Secret, string(body)))
		}
		var res *http.Response
		if res, err = client.Do(req); err == nil {
			res.Body.Close()
			if res.StatusCode < 500 {
				return nil
			}
			err = kernel.Invalid("status %d", res.StatusCode)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
	return err
}
