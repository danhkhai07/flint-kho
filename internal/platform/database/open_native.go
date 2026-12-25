//go:build !js

package database

import (
	"database/sql"
	"net/url"

	_ "modernc.org/sqlite" // written in Go, so the server stays one file that runs anywhere
)

// Open opens a SQLite file. Writers queue up (immediate transactions), readers do not wait for them (WAL).
func Open(path string) (*DB, error) {
	options := url.Values{"_txlock": {"immediate"}, "_pragma": {"busy_timeout(10000)", "journal_mode(WAL)", "foreign_keys(1)", "synchronous(NORMAL)"}}
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: path}).EscapedPath()+"?"+options.Encode())
	if err != nil {
		return nil, err
	}
	if path == ":memory:" {
		db.SetMaxOpenConns(1) // every connection would get its own empty database
	} else {
		db.SetMaxOpenConns(8)
	}
	return &DB{sql: db}, db.Ping()
}

// OpenPlain opens a file as it is, without the settings of a running shop.
func OpenPlain(path string) (*DB, error) {
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: path}).EscapedPath()+"?_pragma=busy_timeout(10000)")
	return &DB{sql: db}, err
}

// OpenCopy opens a file only to look at it.
func OpenCopy(path string) (*DB, error) {
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: path}).EscapedPath()+"?mode=ro&immutable=1")
	return &DB{sql: db}, err
}
