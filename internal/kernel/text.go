package kernel

import (
	"cmp"
	"crypto/rand"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Text trims a typed field and checks its length.
func Text(value, label string, max int) (string, error) {
	if utf8.RuneCountInString(value) > max {
		return "", Invalid("%s: tối đa %d ký tự.", label, max)
	}
	return strings.TrimSpace(value), nil
}

func RequiredText(value, label string, max int) (string, error) {
	out, err := Text(value, label, max)
	if err == nil && out == "" {
		err = Invalid("Nhập %s.", label)
	}
	return out, err
}

// Fields reads several texts and keeps the first refusal, so that a form is checked in one go.
type Fields struct{ Err error }

func (f *Fields) Text(value, label string, max int) string {
	return keep(f, func() (string, error) { return Text(value, label, max) })
}
func (f *Fields) Required(value, label string, max int) string {
	return keep(f, func() (string, error) { return RequiredText(value, label, max) })
}
func (f *Fields) Money(value Num, label string) int64 {
	return keep(f, func() (int64, error) { return value.Money(label) })
}
func keep[T any](f *Fields, read func() (T, error)) (out T) {
	if f.Err == nil {
		out, f.Err = read()
	}
	return out
}

// Clip cuts text to at most max characters.
func Clip(s string, max int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > max {
		return string(r[:max])
	}
	return s
}

// Fold drops accents and capitals: people search "o cam dien" for "Ổ cắm điện".
func Fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if r == 'đ' {
			r = 'd'
		}
		if !unicode.Is(unicode.M, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Matches reports whether any of the texts contains what is searched for.
func Matches(query string, texts ...string) bool {
	want := Fold(query)
	for _, t := range texts {
		if strings.Contains(Fold(t), want) {
			return true
		}
	}
	return false
}

// CSVCell quotes a cell. Text with a leading = + - @ would run as a formula in Excel, so it gets an apostrophe.
func CSVCell(v any) string {
	var s string
	switch v := v.(type) {
	case nil:
	case string:
		if s = v; s != "" && strings.ContainsRune("=+-@\t", rune(s[0])) {
			s = "'" + s
		}
	case float64:
		s = FormatNumber(v)
	default:
		s = fmt.Sprint(v)
	}
	if strings.ContainsAny(s, "\",\r\n") {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

func CSVRow(cells ...any) string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = CSVCell(c)
	}
	return strings.Join(out, ",")
}

// NewID returns a random UUID (version 4).
func NewID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// Times are kept as text in UTC, always in the same shape, so that they sort and compare as text.
const timeLayout = "2006-01-02T15:04:05.000Z"

func Stamp(t time.Time) string { return t.UTC().Format(timeLayout) }
func Now() string              { return Stamp(time.Now()) }

// ReadStamp reads a time sent by a client. Anything else is empty.
func ReadStamp(value string) string {
	for _, layout := range []string{time.RFC3339, dayLayout} {
		if t, err := time.Parse(layout, value); err == nil {
			return Stamp(t)
		}
	}
	return ""
}

// StampOr reads a time sent by a client and falls back to now.
func StampOr(value string) string { return cmp.Or(ReadStamp(value), Now()) }
