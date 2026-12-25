// Package purchasing is the supplier domain (nhà cung cấp): their details, payments and what the shop owes.
package purchasing

import (
	"context"

	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/database"
	"flintsoftware.vn/flint-kho/internal/platform/numbering"
	"flintsoftware.vn/flint-kho/internal/platform/router"
	"flintsoftware.vn/flint-kho/internal/purchasing/app"
	"flintsoftware.vn/flint-kho/internal/purchasing/sqlite"
)

const Name = "purchasing"

var (
	Migrations = sqlite.Migrations
	Tables     = sqlite.Tables
)

func New(db *database.DB, cfg *config.Live, numbers numbering.Numbering, documents app.Documents) *app.Service {
	return &app.Service{Store: sqlite.Store{DB: db, Numbers: numbers}, Documents: documents, Config: cfg}
}

func Routes(r *router.Router, s *app.Service) {
	r.Handle("GET /api/suppliers", func(ctx context.Context, q *router.Request) (router.Response, error) {
		return router.OK(s.Suppliers(ctx))
	})
	r.Handle("GET /api/suppliers/{id}", func(ctx context.Context, q *router.Request) (router.Response, error) {
		return router.OK(s.SupplierDetail(ctx, q.Param("id")))
	})
	router.Save(r, "/api/suppliers", s.SaveSupplier)
	r.Handle("POST /api/suppliers/{id}/payments", func(ctx context.Context, q *router.Request) (router.Response, error) {
		var in app.PaymentInput
		if err := q.Decode(&in); err != nil {
			return router.Response{}, err
		}
		return router.Created(router.Done, s.Pay(ctx, q.Param("id"), in))
	})
	r.Handle("POST /api/suppliers/{id}/payments/{payment}/cancel", func(ctx context.Context, q *router.Request) (router.Response, error) {
		return router.OK(router.Done, s.CancelPayment(ctx, q.Param("id"), q.Param("payment")))
	})
}

var Types = []any{app.SupplierInput{}, app.SupplierView{}, app.SupplierDetail{}, app.PaymentInput{}, app.PaymentView{}}
