package kernel

import "time"

// Clock tells which day it is in the shop. Days are text such as 2026-12-24, so they sort and compare as text.
type Clock struct{ OffsetMinutes int }

const dayLayout = "2006-01-02"

func (c Clock) offset() time.Duration { return time.Duration(c.OffsetMinutes) * time.Minute }

// Day is the calendar day in the shop at a moment kept as text.
func (c Clock) Day(stamp string) string {
	t, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return ""
	}
	return t.UTC().Add(c.offset()).Format(dayLayout)
}
func (c Clock) Today() string { return time.Now().UTC().Add(c.offset()).Format(dayLayout) }

// Start is the moment a day begins in the shop.
func (c Clock) Start(day string) string { return c.At(day, "00:00:00") }

// End is its last second.
func (c Clock) End(day string) string { return c.At(day, "23:59:59") }

// At is a moment on a day, given by the clock on the wall.
func (c Clock) At(day, hour string) string {
	t, _ := time.Parse(dayLayout+" 15:04:05", day+" "+hour)
	return Stamp(t.Add(-c.offset()))
}

// Hour is the time of day in the shop at a moment kept as text.
func (c Clock) Hour(stamp string) string {
	t, _ := time.Parse(time.RFC3339, stamp)
	return t.UTC().Add(c.offset()).Format("15:04:05")
}

// Since is how many days ago a moment was. Today and later are zero.
func (c Clock) Since(stamp string) int { return max(0, DaysBetween(c.Day(stamp), c.Today())) }

// AddMonths goes n months on from a month such as 2026-12.
func AddMonths(month string, n int) string {
	t, _ := time.Parse("2006-01", month)
	return t.AddDate(0, n, 0).Format("2006-01")
}

func AddDays(day string, n int) string {
	t, _ := time.Parse(dayLayout, day)
	return t.AddDate(0, 0, n).Format(dayLayout)
}
func DaysBetween(from, to string) int {
	a, _ := time.Parse(dayLayout, from)
	b, _ := time.Parse(dayLayout, to)
	return int(b.Sub(a).Hours() / 24)
}

// DayOr reads a day typed in a form. Anything else is empty.
func DayOr(value string) string {
	if _, err := time.Parse(dayLayout, value); err != nil {
		return ""
	}
	return value
}
