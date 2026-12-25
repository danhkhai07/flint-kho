//go:build js

package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"math"
	"syscall/js"
)

// OpenJS uses the database that the page has already loaded (SQLite as WebAssembly), through the bridge in
// web/src/demo/transport.ts: script, change and rows.
func OpenJS(raw js.Value) *DB {
	db := sql.OpenDB(connector{raw})
	db.SetMaxOpenConns(1)
	return &DB{sql: db}
}

type connector struct{ raw js.Value }

func (c connector) Connect(context.Context) (driver.Conn, error) { return conn(c), nil }
func (c connector) Driver() driver.Driver                        { return nil }

type conn struct{ raw js.Value }

func (c conn) Close() error { return nil }
func (c conn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepared statements are not used")
}
func (c conn) Begin() (driver.Tx, error) {
	_, err := c.ExecContext(context.Background(), "BEGIN IMMEDIATE", nil)
	return c, err
}
func (c conn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) { return c.Begin() }
func (c conn) Commit() error {
	_, err := c.ExecContext(context.Background(), "COMMIT", nil)
	return err
}
func (c conn) Rollback() error {
	_, err := c.ExecContext(context.Background(), "ROLLBACK", nil)
	return err
}

func (c conn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (_ driver.Result, err error) {
	defer caught(&err)
	if len(args) == 0 {
		return driver.RowsAffected(c.raw.Call("script", query).Int()), nil // may hold several statements
	}
	return driver.RowsAffected(c.raw.Call("change", query, bind(args)).Int()), nil
}

func (c conn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (_ driver.Rows, err error) {
	defer caught(&err)
	out := &rows{}
	return out, json.Unmarshal([]byte(c.raw.Call("rows", query, bind(args)).String()), &out.found)
}

func bind(args []driver.NamedValue) js.Value {
	list := make([]any, len(args))
	for i, a := range args {
		switch v := a.Value.(type) {
		case int64:
			list[i] = float64(v)
		case bool:
			list[i] = 0
			if v {
				list[i] = 1
			}
		default:
			list[i] = v
		}
	}
	return js.ValueOf(list)
}

func caught(err *error) {
	if e := recover(); e != nil {
		if jsErr, ok := e.(js.Error); ok {
			*err = jsErr
			return
		}
		panic(e)
	}
}

type rows struct {
	found struct {
		Columns []string `json:"columns"`
		Values  [][]any  `json:"values"`
	}
}

func (r *rows) Columns() []string { return r.found.Columns }
func (r *rows) Close() error      { return nil }
func (r *rows) Next(dest []driver.Value) error {
	if len(r.found.Values) == 0 {
		return io.EOF
	}
	for i, v := range r.found.Values[0] {
		if f, ok := v.(float64); ok && f == math.Trunc(f) && math.Abs(f) < 1<<53 {
			v = int64(f)
		}
		dest[i] = v
	}
	r.found.Values = r.found.Values[1:]
	return nil
}
