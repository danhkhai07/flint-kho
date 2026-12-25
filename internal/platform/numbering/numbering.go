// Package numbering hands out codes and document numbers such as HH0001 and PN000001.
package numbering

import (
	"context"
	"fmt"
	"strings"

	"flintsoftware.vn/flint-kho/internal/platform/database"
)

var Migrations = []database.Migration{
	database.SQL("CREATE TABLE IF NOT EXISTS counters (key TEXT PRIMARY KEY, value INTEGER NOT NULL)"),
}

type Numbering struct {
	DB       *database.DB
	Prefixes map[string]string // from the configuration: "receipt" -> "PN"
}

// Series says where codes of one kind are stored. Table and Column are written in the code, never typed by a user.
type Series struct {
	Key, Table, Column string
	Width              int
}

func (n Numbering) Prefix(key string) string {
	if p, ok := n.Prefixes[key]; ok {
		return p
	}
	return strings.ToUpper(key[:2])
}

// Next returns the highest number in use plus one, or one above the last number ever given out:
// the number of a deleted draft is not used again. Longer numbers, such as a barcode typed as a code, are not counted on.
func (n Numbering) Next(ctx context.Context, s Series) (string, error) {
	prefix := n.Prefix(s.Key)
	from, key := len([]rune(prefix))+1, s.Table+":"+prefix
	top, err := database.One[int64](ctx, n.DB, fmt.Sprintf(`SELECT max(
		coalesce((SELECT max(CAST(substr(%[2]s,?) AS INTEGER)) FROM %[1]s WHERE substr(%[2]s,1,?)=? COLLATE NOCASE
			AND substr(%[2]s,?) GLOB '[0-9]*' AND substr(%[2]s,?) NOT GLOB '*[^0-9]*'
			AND length(%[2]s)<?+15),0),
		coalesce((SELECT value FROM counters WHERE key=?),0))`, s.Table, s.Column), from, from-1, prefix, from, from, from, key)
	if err != nil {
		return "", err
	}
	next := *top + 1
	if _, err := n.DB.Exec(ctx, "INSERT INTO counters VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, next); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%0*d", prefix, s.Width, next), nil
}
