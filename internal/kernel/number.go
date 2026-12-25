package kernel

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// Round rounds half up, also below zero (-2.5 becomes -2), so that totals match the web app, which uses Math.round.
func Round(v float64) int64 {
	low := math.Floor(v)
	if v-low >= 0.5 {
		low++
	}
	return int64(low)
}

// Worth rounds the value of a line, such as a quantity times a price. It refuses figures that no shop has: beyond them
// the sums would run over.
func Worth(value float64, label string) (int64, error) {
	if !(math.Abs(value) <= maxMoney) {
		return 0, Invalid("%s: thành tiền quá lớn, kiểm tra lại số lượng và đơn giá.", label)
	}
	return Round(value), nil
}

const maxMoney = 1e13

// Precision is how many decimals a quantity keeps: 0 for goods that are counted, 2 or 3 for goods that are weighed.
type Precision int

func (p Precision) Round(v float64) float64 {
	scale := math.Pow10(int(p))
	low := math.Floor(v * scale)
	if v*scale-low >= 0.5 {
		low++
	}
	return low / scale
}

// Num is a number typed in a form: it arrives as a JSON number, as text or empty. Money and Quantity turn it into a value.
type Num struct {
	filled bool
	value  float64
}

func N(v float64) Num { return Num{true, v} }

func (n *Num) UnmarshalJSON(raw []byte) error {
	*n = Num{}
	if bytes.Equal(raw, []byte("null")) {
		return nil
	}
	text := string(raw)
	if raw[0] == '"' {
		if err := json.Unmarshal(raw, &text); err != nil {
			return err
		}
		if text = strings.TrimSpace(text); text == "" {
			return nil
		}
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil {
		v = math.NaN()
	}
	*n = Num{true, v}
	return nil
}

func (n Num) MarshalJSON() ([]byte, error) {
	if !n.filled {
		return []byte("null"), nil
	}
	return json.Marshal(n.value)
}

// Money reads an amount. An empty field is zero.
func (n Num) Money(label string) (int64, error) {
	if !n.filled {
		return 0, nil
	}
	if !(n.value >= 0 && n.value <= maxMoney) { // also refuses NaN
		return 0, Invalid("%s không hợp lệ.", label)
	}
	return Round(n.value), nil
}

// Quantity reads an amount of goods above zero. Empty is refused, not zero: a count left blank must not empty the shelf.
func (n Num) Quantity(label string, p Precision) (float64, error) {
	v, err := n.QuantityOrZero(label, p)
	if err == nil && v == 0 {
		err = Invalid("%s: số lượng không hợp lệ.", label)
	}
	return v, err
}

func (n Num) QuantityOrZero(label string, p Precision) (float64, error) {
	v := p.Round(n.value)
	if !n.filled || !(v >= 0 && v <= 1e9) {
		return 0, Invalid("%s: số lượng không hợp lệ.", label)
	}
	return v, nil
}

// Or replaces an empty field.
func (n Num) Or(v float64) Num {
	if n.filled {
		return n
	}
	return N(v)
}

func FormatNumber(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// FormatVN writes a number the way people here read it: 1.250.000 and 12,5.
func FormatVN(v float64) string {
	whole, part, _ := strings.Cut(strconv.FormatFloat(math.Abs(v), 'f', -1, 64), ".")
	if len(part) > 3 {
		whole, part, _ = strings.Cut(strconv.FormatFloat(math.Abs(v), 'f', 3, 64), ".")
		part = strings.TrimRight(part, "0")
	}
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "." + whole[i:]
	}
	if part != "" {
		whole += "," + part
	}
	if v < 0 {
		whole = "-" + whole
	}
	return whole
}

// Float is the plain value: zero when the field is empty or not a number.
func (n Num) Float() float64 {
	if !n.filled || math.IsNaN(n.value) {
		return 0
	}
	return n.value
}
func (n Num) Filled() bool { return n.filled }

// Within reads a number that must lie between two limits, both included. An empty field is zero.
func (n Num) Within(low, high float64) (float64, bool) {
	v := 0.0
	if n.filled {
		v = n.value
	}
	return v, v >= low && v <= high
}
