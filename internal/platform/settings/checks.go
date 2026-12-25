package settings

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/config"
)

// Check reads a typed value. It returns the clean value, or false when the value cannot be used.
type Check func(raw json.RawMessage) (any, bool)

func read[T any](raw json.RawMessage) (v T, ok bool) {
	return v, string(raw) != "null" && json.Unmarshal(raw, &v) == nil
}

func Text(max int) Check {
	return func(raw json.RawMessage) (any, bool) {
		v, ok := read[string](raw)
		return strings.TrimSpace(v), ok && utf8.RuneCountInString(v) <= max
	}
}

// Filled is a text that may not be left empty.
func Filled(max int) Check {
	return func(raw json.RawMessage) (any, bool) {
		v, ok := Text(max)(raw)
		return v, ok && v != ""
	}
}
func Pattern(expr string) Check {
	re := regexp.MustCompile(expr)
	return func(raw json.RawMessage) (any, bool) { v, ok := read[string](raw); return v, ok && re.MatchString(v) }
}
func Number(low, high float64) Check {
	return func(raw json.RawMessage) (any, bool) {
		n, ok := read[kernel.Num](raw)
		v, inside := n.Within(low, high)
		return v, ok && n.Filled() && inside
	}
}
func Flag(raw json.RawMessage) (any, bool) { return read2[bool](raw) }

func read2[T any](raw json.RawMessage) (any, bool) { v, ok := read[T](raw); return v, ok }

func OneOf(list ...string) Check {
	return func(raw json.RawMessage) (any, bool) {
		v, ok := read[string](raw)
		return v, ok && slices.Contains(list, v)
	}
}

// Words is a list of short names without doubles.
func Words(least int) Check {
	return func(raw json.RawMessage) (any, bool) {
		list, ok := read[[]any](raw)
		out := []string{}
		for _, v := range list {
			if w, isText := v.(string); isText {
				if w = kernel.Clip(w, 60); w != "" && !slices.Contains(out, w) {
					out = append(out, w)
				}
			}
		}
		return out, ok && len(out) >= least && len(out) <= 60
	}
}

// Shape is a group of fields. Fields that are not sent stay as they are.
func Shape(fields map[string]Check) Check {
	return func(raw json.RawMessage) (any, bool) {
		given, ok := read[map[string]json.RawMessage](raw)
		out := map[string]any{}
		for key, check := range fields {
			if value, sent := given[key]; sent && ok {
				out[key], ok = check(value)
			}
		}
		return out, ok
	}
}

var isID = regexp.MustCompile(`^[\w-]{1,40}$`)

// ID keeps the id of an entry, or makes a short one for a new entry.
func ID(id string) string {
	if isID.MatchString(id) {
		return id
	}
	return kernel.NewID()[:8]
}

var picture = regexp.MustCompile(`^(|/[\w./-]+|data:image/(png|jpeg|webp|svg\+xml);base64,[A-Za-z0-9+/=]+)$`)

func Picture(raw json.RawMessage) (any, bool) {
	v, ok := read[string](raw)
	return v, ok && len(v) < 300_000 && picture.MatchString(v)
}

// Weekdays is a list of days of the week, Sunday is 0. One day at least has to stay.
func Weekdays(raw json.RawMessage) (any, bool) {
	list, ok := read[[]int](raw)
	out := slices.Clone(list)
	slices.Sort(out)
	out = append([]int{}, slices.Compact(out)...)
	return out, ok && len(out) < 7 && !slices.ContainsFunc(out, func(d int) bool { return d < 0 || d > 6 })
}

func Rates(raw json.RawMessage) (any, bool) {
	list, ok := read[[]kernel.Num](raw)
	out := []float64{}
	for _, n := range list {
		v, inside := n.Within(0, 100)
		ok = ok && inside
		out = append(out, v)
	}
	slices.Sort(out)
	out = slices.Compact(out)
	return out, ok && len(out) > 0 && len(out) < 12
}

func Groups(raw json.RawMessage) (any, bool) {
	list, ok := read[[]struct {
		ID       string     `json:"id"`
		Label    string     `json:"label"`
		Discount kernel.Num `json:"discount"`
	}](raw)
	if !ok || len(list) == 0 || len(list) > 30 {
		return nil, false
	}
	seen, out := map[string]bool{}, []config.Group{}
	for _, g := range list {
		discount, inside := g.Discount.Within(0, 100)
		group := config.Group{ID: ID(g.ID), Label: strings.TrimSpace(g.Label), Discount: discount}
		if group.Label == "" || utf8.RuneCountInString(g.Label) > 60 || !inside || !g.Discount.Filled() || seen[group.ID] {
			return nil, false
		}
		seen[group.ID] = true
		out = append(out, group)
	}
	return out, true
}

// List is a list of entries with an id and a label. An entry keeps its id for life, so that a new label does not
// touch what is stored with it. read turns what was typed into an entry, name points at its id and its label.
func List[In, Out any](least, most, longest int, read func(In) (Out, bool), name func(*Out) (id, label *string)) Check {
	return func(raw json.RawMessage) (any, bool) {
		list, ok := readAll[In](raw)
		if !ok || len(list) < least || len(list) > most {
			return nil, false
		}
		seen, out := map[string]bool{}, []Out{}
		for _, typed := range list {
			entry, ok := read(typed)
			id, label := name(&entry)
			fits := utf8.RuneCountInString(*label) <= longest
			*id, *label = ID(*id), strings.TrimSpace(*label)
			if !ok || !fits || *label == "" || seen[*id] {
				return nil, false
			}
			seen[*id] = true
			out = append(out, entry)
		}
		return out, true
	}
}

func readAll[T any](raw json.RawMessage) ([]T, bool) { return read[[]T](raw) }

// Company checks who the client is, as it stands on their papers.
var Company = Shape(map[string]Check{"name": Text(160), "address": Text(300), "phone": Text(60), "taxCode": Text(40), "bank": Text(200)})

// Common are the settings every module has.
var Common = []Definition{
	{"brand", "Tên, màu, logo", Shape(map[string]Check{"name": Filled(60), "accent": Pattern(`^#[0-9a-fA-F]{6}$`), "logo": Picture})},
	{"company", "Thông tin cửa hàng", Company},
	{"transfer", "Tài khoản nhận chuyển khoản", Shape(map[string]Check{"bin": Pattern(`^(\d{6})?$`), "account": Pattern(`^[A-Za-z0-9]{0,19}$`), "name": Text(50)})},
	{"units", "Đơn vị tính", Words(1)},
	{"paymentMethods", "Hình thức thanh toán", Words(1)},
	{"taxRates", "Thuế suất", Rates},
	{"defaultTaxRate", "Thuế mặc định", Number(0, 100)},
	{"quoteTerms", "Điều khoản báo giá", Text(1000)},
	{"allowNegativeStock", "Bán khi thiếu tồn", Flag},
}

// CheckTax is a guard: the rate filled in by itself must be one that can be chosen.
func CheckTax(next *config.Config) error {
	if !slices.Contains(next.TaxRates, next.DefaultTaxRate) {
		return kernel.Invalid("Thuế suất mặc định phải nằm trong danh sách thuế suất.")
	}
	return nil
}
