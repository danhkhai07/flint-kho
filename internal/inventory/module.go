// Package inventory is the warehouse domain (kho): stock, warehouses, goods, warehouse documents and average cost.
package inventory

import (
	"context"
	"encoding/base64"
	"strings"

	"flintsoftware.vn/flint-kho/internal/inventory/app"
	"flintsoftware.vn/flint-kho/internal/inventory/domain"
	"flintsoftware.vn/flint-kho/internal/inventory/sqlite"
	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/database"
	"flintsoftware.vn/flint-kho/internal/platform/events"
	"flintsoftware.vn/flint-kho/internal/platform/numbering"
	"flintsoftware.vn/flint-kho/internal/platform/router"
)

const Name = "inventory"

var (
	Migrations = sqlite.Migrations
	Tables     = sqlite.Tables
)

func New(db *database.DB, cfg *config.Live, bus *events.Bus, numbers numbering.Numbering) *app.Service {
	return &app.Service{Store: sqlite.Store{DB: db, Numbers: numbers}, Reports: sqlite.Reports{DB: db}, Events: bus, Config: cfg}
}

func Routes(r *router.Router, s *app.Service) {
	r.Handle("GET /api/overview", func(ctx context.Context, q *router.Request) (router.Response, error) {
		return router.OK(s.Overview(ctx))
	})
	r.Handle("GET /api/warehouses", func(ctx context.Context, q *router.Request) (router.Response, error) {
		return router.OK(s.Warehouses(ctx))
	})
	r.Handle("GET /api/categories", func(ctx context.Context, q *router.Request) (router.Response, error) {
		return router.OK(s.Categories(ctx))
	})
	router.Save(r, "/api/warehouses", s.SaveWarehouse)

	r.Handle("GET /api/items", func(ctx context.Context, q *router.Request) (router.Response, error) {
		rows, err := s.Items(ctx, q.Query.Get("q"))
		if err != nil {
			return router.Response{}, err
		}
		images, err := s.Images(ctx)
		for i := range rows {
			rows[i].Image = images[rows[i].ID]
		}
		return router.OK(rows, err)
	})
	r.Handle("GET /api/items/{id}", func(ctx context.Context, q *router.Request) (router.Response, error) {
		return router.OK(s.ItemDetail(ctx, q.Param("id")))
	})
	router.Save(r, "/api/items", s.SaveItem)
	if s.Pictures != nil {
		pictures(r, s)
	}

	stockFilter := func(q *router.Request) app.StockFilter {
		return app.StockFilter{Warehouse: q.Query.Get("warehouse"), Category: q.Query.Get("category"), Query: q.Query.Get("q"), State: q.Query.Get("filter")}
	}
	r.Handle("GET /api/stock", func(ctx context.Context, q *router.Request) (router.Response, error) {
		rows, err := s.Stock(ctx, stockFilter(q))
		if err != nil {
			return router.Response{}, err
		}
		images, err := s.Images(ctx)
		for i := range rows {
			rows[i].Image = images[rows[i].ID]
		}
		return router.OK(rows, err)
	})
	r.Handle("GET /api/stock.csv", func(ctx context.Context, q *router.Request) (router.Response, error) {
		csv, err := s.StockCSV(ctx, stockFilter(q))
		return router.Response{Status: 200, Body: csv, Type: "text/csv; charset=utf-8", Filename: "ton-kho.csv"}, err
	})

	r.Handle("GET /api/documents", func(ctx context.Context, q *router.Request) (router.Response, error) {
		return router.OK(s.Documents(ctx, app.DocumentFilter{Type: q.Query.Get("type"), Status: q.Query.Get("status"), Warehouse: q.Query.Get("warehouse"),
			Supplier: q.Query.Get("supplier"), Reason: q.Query.Get("reason"), From: q.Query.Get("from"), To: q.Query.Get("to"), Query: q.Query.Get("q")}))
	})
	r.Handle("GET /api/documents/{id}", func(ctx context.Context, q *router.Request) (router.Response, error) {
		return router.OK(s.DocumentView(ctx, q.Param("id")))
	})
	save := func(ctx context.Context, q *router.Request) (*app.DocumentView, error) {
		var in app.DocumentInput
		if err := q.Decode(&in); err != nil {
			return nil, err
		}
		id, err := s.SaveDocument(ctx, q.Param("id"), in)
		if err != nil {
			return nil, err
		}
		return s.DocumentView(ctx, id)
	}
	r.Handle("POST /api/documents", func(ctx context.Context, q *router.Request) (router.Response, error) {
		return router.Created(save(ctx, q))
	})
	r.Handle("PUT /api/documents/{id}", func(ctx context.Context, q *router.Request) (router.Response, error) {
		return router.OK(save(ctx, q))
	})
	r.Handle("DELETE /api/documents/{id}", func(ctx context.Context, q *router.Request) (router.Response, error) {
		return router.OK(router.Done, s.DeleteDocument(ctx, q.Param("id")))
	})
	for action, do := range map[string]func(context.Context, string) error{"complete": s.CompleteDocument, "cancel": s.CancelDocument} {
		r.Handle("POST /api/documents/{id}/"+action, func(ctx context.Context, q *router.Request) (router.Response, error) {
			if err := do(ctx, q.Param("id")); err != nil {
				return router.Response{}, err
			}
			return router.OK(s.DocumentView(ctx, q.Param("id")))
		})
	}
}

func pictures(r *router.Router, s *app.Service) {
	r.Handle("PUT /api/items/{id}/image", func(ctx context.Context, q *router.Request) (router.Response, error) {
		var in app.PictureInput
		if err := q.Decode(&in); err != nil {
			return router.Response{}, err
		}
		return router.OK(router.Done, s.SavePicture(ctx, q.Param("id"), in.Data))
	})
	r.Handle("GET /api/items/{id}/image", func(ctx context.Context, q *router.Request) (router.Response, error) {
		data, err := s.Pictures.Picture(ctx, q.Param("id"))
		if err != nil {
			return router.Response{}, err
		}
		kind, text, ok := strings.Cut(strings.TrimPrefix(data, "data:"), ";base64,")
		raw, err := base64.StdEncoding.DecodeString(text)
		if !ok || err != nil {
			return router.Response{}, kernel.NotFound("")
		}
		return router.Response{Status: 200, Body: string(raw), Type: kind, Lasting: true}, nil
	})
}

// Types lists what the web app needs to know; Unions are texts with a fixed set of values.
var Types = []any{app.WarehouseInput{}, app.WarehouseView{}, app.ItemInput{}, app.PictureInput{}, app.ItemView{}, app.ItemDetail{}, app.StockRow{},
	app.DocumentInput{}, app.DocumentRow{}, app.DocumentView{}, app.Overview{}}
var Unions = []any{domain.DocumentTypes, domain.Statuses}
