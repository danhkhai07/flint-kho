// Package kernel holds the few things every business domain shares: errors, numbers, text and identifiers.
// It knows nothing about databases, HTTP or any one domain.
package kernel

import (
	"errors"
	"fmt"
)

type Kind int

const (
	KindInvalid Kind = iota + 1
	KindNotFound
	KindUnauthorized
	KindForbidden
	KindTooLarge
	KindTooMany
	KindConflict
)

// Error is a refusal the user should read. Any other error is a fault of ours: it is logged and never shown.
type Error struct {
	Kind    Kind
	Message string
	Need    string // what the person lacks, so that the screen can ask someone who has it: a permission, or "shift"
	Twin    string // the id of the entry that is already there, when they may see it
}

func (e *Error) Error() string { return e.Message }

func Refuse(kind Kind, format string, args ...any) error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...)}
}
func Invalid(format string, args ...any) error { return Refuse(KindInvalid, format, args...) }
func NotFound(what string) error {
	if what == "" {
		return Refuse(KindNotFound, "Không tìm thấy.")
	}
	return Refuse(KindNotFound, "Không tìm thấy %s.", what)
}

// AsError returns the refusal inside err, or nil when err is a fault.
func AsError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return nil
}
