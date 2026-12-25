// Package session remembers which browsers have signed in. Only a digest of each token is stored, so a stolen copy
// of the database lets nobody in.
package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"flintsoftware.vn/flint-kho/internal/platform/database"
)

var Migrations = []database.Migration{
	database.SQL("CREATE TABLE IF NOT EXISTS sessions (digest TEXT PRIMARY KEY, expires INTEGER NOT NULL)"),
	database.AddColumn("sessions", "user_id", "TEXT NOT NULL DEFAULT ''"),
}

const Life = 7 * 24 * time.Hour

type Store struct{ *database.DB }
type Session struct {
	Digest  string `json:"digest"`
	Expires int64  `json:"expires"`
	UserID  string `json:"user_id"` // empty where the whole shop shares one password
}

func digest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Random returns n random bytes as text.
func Random(n int) string {
	raw := make([]byte, n)
	rand.Read(raw)
	return hex.EncodeToString(raw)
}

// Start returns the token for the browser.
func (s Store) Start(ctx context.Context, userID string) (token string, err error) {
	token = Random(32)
	now := time.Now()
	if _, err = s.Exec(ctx, "DELETE FROM sessions WHERE expires<?", now.UnixMilli()); err == nil {
		_, err = s.Exec(ctx, "INSERT INTO sessions(digest,expires,user_id) VALUES (?,?,?)", digest(token), now.Add(Life).UnixMilli(), userID)
	}
	return token, err
}

// Find returns the session of a token, or nil.
func (s Store) Find(ctx context.Context, token string) (*Session, error) {
	if token == "" {
		return nil, nil
	}
	return database.One[Session](ctx, s.DB, "SELECT digest,expires,user_id FROM sessions WHERE digest=? AND expires>?", digest(token), time.Now().UnixMilli())
}

// Renew keeps people signed in who come back every day. It reports whether the browser needs its cookie again.
func (s Store) Renew(ctx context.Context, v *Session) (bool, error) {
	now := time.Now()
	if v.Expires-now.UnixMilli() > Life.Milliseconds()/2 {
		return false, nil
	}
	_, err := s.Exec(ctx, "UPDATE sessions SET expires=? WHERE digest=?", now.Add(Life).UnixMilli(), v.Digest)
	return err == nil, err
}

func (s Store) End(ctx context.Context, token string) error {
	_, err := s.Exec(ctx, "DELETE FROM sessions WHERE digest=?", digest(token))
	return err
}
