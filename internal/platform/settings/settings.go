// Package settings keeps the part of the configuration that is changed on screen. It is stored in the database
// and wins over the configuration file.
package settings

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/database"
)

var Migrations = []database.Migration{
	database.SQL("CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL)"),
}

// Definition is one setting. Check cleans what was typed and refuses what cannot work.
type Definition struct {
	Key, Name string
	Check     Check
}

type Service struct {
	DB          *database.DB
	Live        *config.Live
	Definitions []Definition
	// Derive fills in what follows from other data, such as the names of the people who may sell.
	Derive []func(ctx context.Context, c *config.Config) error
	// Guards refuse a change that would break existing data.
	Guards []func(ctx context.Context, next *config.Config, changed []string) error
	file   map[string]json.RawMessage
	base   *config.Config
}

// New takes the configuration as it was read from the file, both parsed and as text.
func New(db *database.DB, live *config.Live, raw []byte) (*Service, error) {
	s := &Service{DB: db, Live: live, base: live.Get()}
	return s, json.Unmarshal(raw, &s.file)
}

func (s *Service) stored(ctx context.Context) (map[string]json.RawMessage, error) {
	rows, err := database.All[struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}](ctx, s.DB, "SELECT key, value FROM settings")
	out := map[string]json.RawMessage{}
	for _, r := range rows {
		out[r.Key] = json.RawMessage(r.Value)
	}
	return out, err
}

// merge puts one value over another. Of a group of fields only the given ones change.
func merge(old, change json.RawMessage) (json.RawMessage, error) {
	if len(old) == 0 || old[0] != '{' || len(change) == 0 || change[0] != '{' {
		return change, nil
	}
	var fields, over map[string]json.RawMessage
	if err := json.Unmarshal(old, &fields); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(change, &over); err != nil {
		return nil, err
	}
	maps.Copy(fields, over)
	return json.Marshal(fields)
}

// Refresh works the configuration out again after something it depends on has changed. Others see it after the commit.
func (s *Service) Refresh(ctx context.Context) (*config.Config, error) {
	stored, err := s.stored(ctx)
	if err != nil {
		return nil, err
	}
	all := maps.Clone(s.file)
	for key, value := range stored {
		if all[key], err = merge(s.file[key], value); err != nil {
			return nil, err
		}
	}
	raw, err := json.Marshal(all)
	if err != nil {
		return nil, err
	}
	next, err := config.Parse(raw)
	if err != nil {
		return nil, err
	}
	next.Demo = s.base.Demo // decided when the program starts
	for _, derive := range s.Derive {
		if err := derive(ctx, next); err != nil {
			return nil, err
		}
	}
	s.DB.AfterCommit(ctx, func() { s.Live.Set(next) })
	return next, nil
}

// Put stores a value without a check, for settings that have a page of their own.
func (s *Service) Put(ctx context.Context, key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(ctx, "INSERT INTO settings VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, string(raw))
	return err
}

// Get reads a value kept with Put.
func (s *Service) Get(ctx context.Context, key string, value any) error {
	raw, err := database.One[string](ctx, s.DB, "SELECT value FROM settings WHERE key=?", key)
	if err != nil || raw == nil {
		return err
	}
	return json.Unmarshal([]byte(*raw), value)
}

// Save changes settings and returns the configuration as it will be.
func (s *Service) Save(ctx context.Context, data map[string]json.RawMessage) (next *config.Config, err error) {
	err = s.DB.Tx(ctx, func(ctx context.Context) error {
		stored, err := s.stored(ctx)
		if err != nil {
			return err
		}
		keys := slices.Sorted(maps.Keys(data))
		for _, key := range keys {
			i := slices.IndexFunc(s.Definitions, func(d Definition) bool { return d.Key == key })
			var value any
			ok := i >= 0
			if ok {
				value, ok = s.Definitions[i].Check(data[key])
			}
			if !ok {
				return kernel.Invalid("Giá trị của \"%s\" không hợp lệ.", key)
			}
			raw, err := json.Marshal(value)
			if err != nil {
				return err
			}
			if raw, err = merge(stored[key], raw); err != nil {
				return err
			}
			if err := s.Put(ctx, key, json.RawMessage(raw)); err != nil {
				return err
			}
		}
		if next, err = s.Refresh(ctx); err != nil {
			return err
		}
		for _, guard := range s.Guards {
			if err := guard(ctx, next, keys); err != nil {
				return err
			}
		}
		return nil
	})
	return next, err
}

// Names says in words which settings were changed, for the log.
func (s *Service) Names(keys []string) string {
	out := make([]string, len(keys))
	for i, key := range keys {
		out[i] = key
		if j := slices.IndexFunc(s.Definitions, func(d Definition) bool { return d.Key == key }); j >= 0 {
			out[i] = s.Definitions[j].Name
		}
	}
	return strings.Join(out, ", ")
}
