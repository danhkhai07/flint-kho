// Package database wraps database/sql with the three things every domain needs: a transaction that travels in the
// context, rows read straight into structs, and versioned schema changes. The driver is chosen by the program:
// SQLite in the server (open_native.go), SQLite compiled to WebAssembly in the browser demo (open_js.go).
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
)

type DB struct{ sql *sql.DB }

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}
type txKey struct{ db *DB }

// transaction is one unit of work: everything between its start and its commit sees the same data.
type transaction struct {
	*sql.Tx
	writes bool
	after  []func()
	memo   map[any]any
}

func (d *DB) current(ctx context.Context) *transaction {
	tx, _ := ctx.Value(txKey{d}).(*transaction)
	return tx
}

func (d *DB) q(ctx context.Context) querier {
	if tx := d.current(ctx); tx != nil {
		return tx.Tx
	}
	return d.sql
}

func (d *DB) Close() error { return d.sql.Close() }

// Tx runs fn in a transaction. A call inside another one joins it, so a whole request is all or nothing,
// also when one domain calls the next. Everything inside must use the context fn receives.
func (d *DB) Tx(ctx context.Context, fn func(ctx context.Context) error) error {
	if tx := d.current(ctx); tx != nil {
		if !tx.writes {
			return errors.New("a page tried to change data while reading")
		}
		return fn(ctx)
	}
	return d.run(ctx, true, fn)
}

// Read gives fn one unchanging view of the data, whatever others save in the meantime.
func (d *DB) Read(ctx context.Context, fn func(ctx context.Context) error) error {
	if d.current(ctx) != nil {
		return fn(ctx)
	}
	return d.run(ctx, false, fn)
}

func (d *DB) run(ctx context.Context, writes bool, fn func(ctx context.Context) error) error {
	raw, err := d.sql.BeginTx(ctx, &sql.TxOptions{ReadOnly: !writes})
	if err != nil {
		return err
	}
	defer raw.Rollback() // does nothing after a commit
	tx := &transaction{Tx: raw, writes: writes, memo: map[any]any{}}
	if err := fn(context.WithValue(ctx, txKey{d}, tx)); err != nil {
		return err
	}
	if err := raw.Commit(); err != nil {
		return err
	}
	for _, do := range tx.after {
		do()
	}
	return nil
}

// Writing reports whether ctx belongs to a transaction whose changes others cannot see yet.
func (d *DB) Writing(ctx context.Context) bool { tx := d.current(ctx); return tx != nil && tx.writes }

// AfterCommit runs do once the data is safely stored, and not at all when the transaction is undone.
func (d *DB) AfterCommit(ctx context.Context, do func()) {
	if tx := d.current(ctx); tx != nil {
		tx.after = append(tx.after, do)
		return
	}
	do()
}

// Memo keeps things that were worked out during one transaction. Outside a transaction it remembers nothing.
func (d *DB) Memo(ctx context.Context) map[any]any {
	if tx := d.current(ctx); tx != nil {
		return tx.memo
	}
	return map[any]any{}
}

func (d *DB) Exec(ctx context.Context, query string, args ...any) (changed int64, err error) {
	res, err := d.q(ctx).ExecContext(ctx, query, args...)
	if err != nil {
		return 0, fmt.Errorf("%w in %.80s", err, query)
	}
	return res.RowsAffected()
}

// All reads every row into a T. Columns are matched with the json names of the fields (embedded structs included),
// and a column without a field is an error. A T that is not a struct takes the first column.
func All[T any](ctx context.Context, d *DB, query string, args ...any) ([]T, error) {
	rows, err := d.q(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%w in %.80s", err, query)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	paths, err := fieldPaths(reflect.TypeFor[T](), columns)
	if err != nil {
		return nil, fmt.Errorf("%w in %.80s", err, query)
	}
	out := []T{}
	for rows.Next() {
		var item T
		targets := []any{&item}
		if paths != nil {
			targets = targets[:0]
			v := reflect.ValueOf(&item).Elem()
			for _, path := range paths {
				targets = append(targets, v.FieldByIndex(path).Addr().Interface())
			}
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, fmt.Errorf("%w in %.80s", err, query)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// One reads the first row, or returns nil when there is none.
func One[T any](ctx context.Context, d *DB, query string, args ...any) (*T, error) {
	rows, err := All[T](ctx, d, query, args...)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func Exists(ctx context.Context, d *DB, query string, args ...any) (bool, error) {
	row, err := One[int64](ctx, d, "SELECT EXISTS("+query+")", args...)
	return row != nil && *row == 1, err
}

var pathCache sync.Map

func fieldPaths(t reflect.Type, columns []string) ([][]int, error) {
	if t.Kind() != reflect.Struct || reflect.PointerTo(t).Implements(reflect.TypeFor[sql.Scanner]()) {
		if len(columns) != 1 {
			return nil, errors.New("one column expected")
		}
		return nil, nil
	}
	cached, ok := pathCache.Load(t)
	if !ok {
		byName := map[string][]int{}
		for _, f := range reflect.VisibleFields(t) {
			if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != "" && name != "-" && !f.Anonymous {
				byName[name] = f.Index
			}
		}
		cached, _ = pathCache.LoadOrStore(t, byName)
	}
	out := make([][]int, len(columns))
	for i, c := range columns {
		if out[i], ok = cached.(map[string][]int)[c]; !ok {
			return nil, fmt.Errorf("%s has no field for column %s", t, c)
		}
	}
	return out, nil
}

// Migration changes the schema by one step. Steps are never edited after a release: add the next one.
type Migration func(ctx context.Context, d *DB) error

func SQL(script string) Migration {
	return func(ctx context.Context, d *DB) error { _, err := d.Exec(ctx, script); return err }
}

// AddColumn skips a column that is already there, which happens in files made by the JavaScript releases.
func AddColumn(table, column, definition string) Migration {
	return func(ctx context.Context, d *DB) error {
		found, err := Exists(ctx, d, "SELECT 1 FROM pragma_table_info(?) WHERE name=?", table, column)
		if err != nil || found {
			return err
		}
		_, err = d.Exec(ctx, "ALTER TABLE "+table+" ADD COLUMN "+column+" "+definition)
		return err
	}
}

// Migrate brings one domain's tables up to date. A database newer than the program is refused.
func (d *DB) Migrate(ctx context.Context, domain string, steps []Migration) error {
	return d.Tx(ctx, func(ctx context.Context) error {
		if _, err := d.Exec(ctx, "CREATE TABLE IF NOT EXISTS schema_versions (domain TEXT PRIMARY KEY, version INTEGER NOT NULL)"); err != nil {
			return err
		}
		done, err := One[int](ctx, d, "SELECT version FROM schema_versions WHERE domain=?", domain)
		if err != nil {
			return err
		}
		from := 0
		if done != nil {
			from = *done
		}
		if from > len(steps) {
			return fmt.Errorf("the database has %s version %d, this program knows %d: use a newer release", domain, from, len(steps))
		}
		for i, step := range steps[from:] {
			if err := step(ctx, d); err != nil {
				return fmt.Errorf("%s step %d: %w", domain, from+i+1, err)
			}
		}
		_, err = d.Exec(ctx, "INSERT INTO schema_versions VALUES (?,?) ON CONFLICT(domain) DO UPDATE SET version=excluded.version", domain, len(steps))
		return err
	})
}
