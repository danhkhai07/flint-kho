package app

import (
	"context"

	"flintsoftware.vn/flint-kho/internal/inventory/domain"
)

// Ports: what the use cases need from outside. The sqlite package provides the first two, purchasing the third.

// Store saves and loads what the rules work on.
type Store interface {
	Tx(ctx context.Context, fn func(ctx context.Context) error) error

	Warehouse(ctx context.Context, id string) (*domain.Warehouse, error)
	SaveWarehouse(ctx context.Context, w domain.Warehouse, isNew bool) error
	WarehouseHoldsStock(ctx context.Context, id string) (bool, error)
	NextWarehouseCode(ctx context.Context) (string, error)
	WarehouseCodeTaken(ctx context.Context, code, exceptID string) (bool, error)

	Item(ctx context.Context, id string) (*domain.Item, error)
	SaveItem(ctx context.Context, i domain.Item, isNew bool) error
	ItemHoldsStock(ctx context.Context, id string) (bool, error)
	NextItemCode(ctx context.Context) (string, error)
	ItemCodeTaken(ctx context.Context, code, exceptID string) (bool, error)
	ItemsThatMoved(ctx context.Context) ([]string, error)
	SetCost(ctx context.Context, itemID string, cost int64) error
	CategoryID(ctx context.Context, name string) (string, error) // makes the category when it is new

	ItemRefs(ctx context.Context, ids []string) (map[string]domain.ItemRef, error)
	Cards(ctx context.Context, itemIDs []string, policy domain.Policy) (domain.Cards, error)
	SaveCards(ctx context.Context, cards domain.Cards, documentID string) error
	SaveMovements(ctx context.Context, cards domain.Cards, order []string) (ledgerIDs []int64, err error) // without a document

	Document(ctx context.Context, id string) (*domain.Document, error)
	NextDocumentNumber(ctx context.Context, t domain.DocumentType) (string, error)
	SaveDocument(ctx context.Context, d *domain.Document, isNew bool) error
	DeleteDocument(ctx context.Context, id string) error
	Movements(ctx context.Context, documentID string) ([]domain.Movement, error) // newest first, without reversals
}

// Reports answers the questions of the screens. It may join tables of other domains, but only to read.
type Reports interface {
	Warehouses(ctx context.Context) ([]WarehouseView, error)
	Categories(ctx context.Context) ([]string, error)
	Items(ctx context.Context, query string) ([]ItemView, error)
	ItemDetail(ctx context.Context, id string) (*ItemDetail, error)
	Documents(ctx context.Context, f DocumentFilter) ([]DocumentRow, error)
	DocumentView(ctx context.Context, id string) (*DocumentView, error)
	Stock(ctx context.Context, f StockFilter) ([]StockRow, error)
	StockTotals(ctx context.Context) (value, qty float64, err error)
	Drafts(ctx context.Context) (int, error)
	Flows(ctx context.Context, since string, utcOffsetMinutes int) ([]Flow, error)
	TopIssued(ctx context.Context, since string) ([]TopItem, error)
}

// Pictures of goods. An address of a picture, or the picture itself as a data URL.
type Pictures interface {
	Pictures(ctx context.Context) (map[string]string, error)
	Picture(ctx context.Context, itemID string) (string, error)
	SavePicture(ctx context.Context, itemID, data string) error // empty data removes it
}

type Suppliers interface {
	Exists(ctx context.Context, id string) (bool, error)
	TotalPayable(ctx context.Context) (int64, error)
}
