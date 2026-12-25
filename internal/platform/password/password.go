// Package password turns passwords into something safe to store. The JavaScript releases use the same form.
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"strings"

	"golang.org/x/crypto/scrypt"
)

func derive(password, salt string) ([]byte, error) {
	return scrypt.Key([]byte(password), []byte(salt), 1<<14, 8, 1, 32)
}

func Hash(password string) (string, error) {
	raw := make([]byte, 16)
	rand.Read(raw)
	salt := hex.EncodeToString(raw)
	key, err := derive(password, salt)
	return salt + ":" + hex.EncodeToString(key), err
}

// Valid reports whether a stored value has the right form.
func Valid(stored string) bool {
	salt, hash, _ := strings.Cut(stored, ":")
	raw, err := hex.DecodeString(hash)
	return err == nil && len(raw) == 32 && salt != ""
}

// Verify takes as long for an account that does not exist (stored is empty) as for a wrong password.
func Verify(password, stored string) bool {
	known := Valid(stored)
	if !known {
		stored = "0:" + strings.Repeat("00", 32)
	}
	if len(password) >= 512 {
		return false
	}
	salt, hash, _ := strings.Cut(stored, ":")
	want, _ := hex.DecodeString(hash)
	got, err := derive(password, salt)
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1 && known
}
