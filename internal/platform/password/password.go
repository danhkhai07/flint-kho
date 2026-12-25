// Package password turns passwords into something safe to store.
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/scrypt"
)

// The cost of a new password: Argon2id with 19 MiB and two passes. It is written in front of every stored value, so it
// can be raised later without locking anybody out. No "$" in the form, because env files give that sign a meaning.
const form = "argon2id:19456:2:1:"

const memory, passes, lanes, size = 19 * 1024, 2, 1, 32

func derive(password, salt string) []byte {
	return argon2.IDKey([]byte(password), []byte(salt), passes, memory, lanes, size)
}

// Hash returns what to store: form, salt and key.
func Hash(password string) (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	salt := hex.EncodeToString(raw)
	return fmt.Sprintf("%s%s:%x", form, salt, derive(password, salt)), nil
}

// parts reads a stored value. old is the form of the first releases, scrypt written as salt:key.
func parts(stored string) (salt string, key []byte, old, ok bool) {
	rest, isNew := strings.CutPrefix(stored, form)
	salt, text, _ := strings.Cut(rest, ":")
	key, err := hex.DecodeString(text)
	return salt, key, !isNew, err == nil && len(key) == size && salt != ""
}

// Valid reports whether a stored value has a form that Verify can read.
func Valid(stored string) bool { _, _, _, ok := parts(stored); return ok }

// Outdated reports whether a password should be hashed again the next time it is typed.
func Outdated(stored string) bool { return !strings.HasPrefix(stored, form) }

// Verify takes as long for an account that does not exist (stored is empty) as for a wrong password.
func Verify(password, stored string) bool {
	if len(password) >= 512 {
		return false
	}
	salt, want, old, known := parts(stored)
	if !known {
		salt, want, old = "0", make([]byte, size), false
	}
	var got []byte
	if old {
		var err error
		if got, err = scrypt.Key([]byte(password), []byte(salt), 1<<14, 8, 1, size); err != nil {
			return false
		}
	} else {
		got = derive(password, salt)
	}
	return subtle.ConstantTimeCompare(got, want) == 1 && known
}
