// Package suite puts the domains together into one application. The web server, the browser demo and the tests
// all start here, so they run the same program.
package suite

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"flintsoftware.vn/flint-kho/internal/access"
	"flintsoftware.vn/flint-kho/internal/inventory"
	stock "flintsoftware.vn/flint-kho/internal/inventory/app"
	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/database"
	"flintsoftware.vn/flint-kho/internal/platform/events"
	"flintsoftware.vn/flint-kho/internal/platform/numbering"
	"flintsoftware.vn/flint-kho/internal/platform/router"
	"flintsoftware.vn/flint-kho/internal/platform/session"
	"flintsoftware.vn/flint-kho/internal/platform/settings"
	"flintsoftware.vn/flint-kho/internal/purchasing"
	buying "flintsoftware.vn/flint-kho/internal/purchasing/app"
)

type Suite struct {
	DB         *database.DB
	Config     *config.Live
	Router     *router.Router
	Inventory  *stock.Service
	Purchasing *buying.Service
	Access     *access.Service // nil in products with one password for the whole shop
	Guard      *access.Guard

	settings *settings.Service
	bus      *events.Bus
	numbers  numbering.Numbering
	seed     []byte
	tables   []string // to empty before the sample data is loaded again
	domains  []string // whose tables this program keeps up to date
}

type part struct {
	domain string
	steps  []database.Migration
}

// New opens the application on a database, bringing its tables up to date. file is the text the configuration was
// read from. With a seed, an empty database is filled with sample data that visitors can load again.
func New(ctx context.Context, db *database.DB, cfg *config.Config, file, seed []byte) (*Suite, error) {
	s := &Suite{DB: db, Config: config.NewLive(cfg), Router: &router.Router{}, bus: events.NewBus(), numbers: numbering.Numbering{DB: db, Prefixes: cfg.Numbering}, seed: seed}
	if err := s.migrate(ctx, part{"auth", session.Migrations}, part{"numbering", numbering.Migrations}, part{inventory.Name, inventory.Migrations}, part{purchasing.Name, purchasing.Migrations}); err != nil {
		return nil, err
	}
	s.Inventory = inventory.New(db, s.Config, s.bus, s.numbers)
	s.Purchasing = purchasing.New(db, s.Config, s.numbers, s.Inventory)
	s.Inventory.Suppliers = s.Purchasing
	s.Purchasing.Listen(s.bus)
	s.tables = append(append([]string{"counters"}, purchasing.Tables...), inventory.Tables...)

	if cfg.Accounts && s.Access == nil {
		if err := s.addWarehouse(ctx, file); err != nil {
			return nil, err
		}
	}
	inventory.Routes(s.Router, s.Inventory)
	purchasing.Routes(s.Router, s.Purchasing)

	if seed == nil {
		return s, s.prepare(ctx)
	}
	s.Router.Handle("POST /api/demo/reset", func(ctx context.Context, _ *router.Request) (router.Response, error) {
		return router.OK(router.Done, s.LoadDemo(ctx))
	})
	used, err := database.Exists(ctx, db, "SELECT 1 FROM warehouses")
	if err == nil && !used {
		err = s.LoadDemo(ctx)
	}
	if err == nil && s.Access != nil {
		err = s.Access.DemoPeople(ctx)
	}
	return s, err
}

func (s *Suite) migrate(ctx context.Context, parts ...part) error {
	for _, p := range parts {
		if err := s.DB.Migrate(ctx, p.domain, p.steps); err != nil {
			return err
		}
		s.domains = append(s.domains, p.domain)
	}
	return nil
}

// Strange names the parts of the database that belong to a module which is not switched on here.
func (s *Suite) Strange(ctx context.Context) ([]string, error) {
	found, err := database.All[string](ctx, s.DB, "SELECT domain FROM schema_versions ORDER BY domain")
	return slices.DeleteFunc(found, func(d string) bool { return slices.Contains(s.domains, d) }), err
}

// Answer carries out a request. person is nil in products without accounts.
func (s *Suite) Answer(ctx context.Context, req *router.Request, person *config.Person) router.Response {
	if s.Guard != nil {
		return s.Guard.Serve(ctx, req, person)
	}
	return s.Router.Serve(ctx, req)
}

// prepare gives a new shop what it needs before the first sale.
func (s *Suite) prepare(ctx context.Context) error {
	if s.Access == nil {
		return nil
	}
	first := "Cửa hàng"
	if !s.Config.Get().Sells() {
		first = "Kho chính"
	}
	return s.DB.Tx(ctx, func(ctx context.Context) error {
		used, err := database.Exists(ctx, s.DB, "SELECT 1 FROM warehouses")
		if err == nil && !used {
			_, err = s.Inventory.SaveWarehouse(ctx, "", stock.WarehouseInput{Name: first})
		}
		return err
	})
}

// LoadDemo throws everything away and loads the sample data through the same use cases a person goes through.
func (s *Suite) LoadDemo(ctx context.Context) (err error) {
	if s.seed == nil {
		return errors.New("no sample data")
	}
	var data seedData
	if err := json.Unmarshal(s.seed, &data); err != nil {
		return err
	}
	before := s.Config.Get()
	defer func() {
		if err != nil {
			s.Config.Set(before)
		}
	}()
	return s.DB.Tx(ctx, func(ctx context.Context) error {
		if _, err := s.DB.Exec(ctx, "PRAGMA defer_foreign_keys=ON"); err != nil { // checked at the end, so the order does not matter
			return err
		}
		for _, t := range s.tables {
			if _, err := s.DB.Exec(ctx, "DELETE FROM "+t); err != nil {
				return err
			}
		}
		if s.settings != nil { // the sample data is made with the settings of the file
			fresh, err := s.settings.Refresh(ctx)
			if err != nil {
				return err
			}
			s.Config.Set(fresh)
		}
		if err := data.load(ctx, s); err != nil || s.Access == nil {
			return err
		}
		return s.Access.DemoPeople(ctx)
	})
}

func ref(ids map[string]string, code string) (string, error) {
	if id, ok := ids[code]; ok || code == "" {
		return id, nil
	}
	return "", kernel.Invalid("sample data: unknown code %s", code)
}
