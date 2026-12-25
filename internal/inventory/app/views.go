package app

import (
	"encoding/json"

	"flintsoftware.vn/flint-kho/internal/inventory/domain"
	"flintsoftware.vn/flint-kho/internal/kernel"
)

// What the API takes and gives. cmd/gentypes turns these into TypeScript, so the web app cannot fall behind.

type WarehouseInput struct {
	Code    string `json:"code,omitempty"`
	Name    string `json:"name"`
	Address string `json:"address,omitempty"`
	Active  *bool  `json:"active,omitempty"`
}
type ItemInput struct {
	Code     string         `json:"code,omitempty"`
	Name     string         `json:"name"`
	Unit     string         `json:"unit"`
	Category string         `json:"category,omitempty"`
	Barcode  string         `json:"barcode,omitempty"`
	Cost     kernel.Num     `json:"cost,omitempty"`
	Price    kernel.Num     `json:"price,omitempty"`
	MinStock kernel.Num     `json:"min_stock,omitempty"`
	Fields   map[string]any `json:"fields,omitempty"`
	Note     string         `json:"note,omitempty"`
	Active   *bool          `json:"active,omitempty"`
}
type DocumentInput struct {
	Type          domain.DocumentType `json:"type,omitempty"`
	WarehouseID   string              `json:"warehouse_id"`
	ToWarehouseID string              `json:"to_warehouse_id,omitempty"`
	SupplierID    string              `json:"supplier_id,omitempty"`
	Reason        string              `json:"reason,omitempty"`
	Note          string              `json:"note,omitempty"`
	Ref           string              `json:"ref,omitempty"`
	OccurredAt    string              `json:"occurred_at,omitempty"`
	Discount      kernel.Num          `json:"discount,omitempty"`
	Paid          kernel.Num          `json:"paid,omitempty"`
	Lines         []LineInput         `json:"lines"`
	Complete      bool                `json:"complete,omitempty"`
}
type LineInput struct {
	ItemID    string     `json:"item_id"`
	Qty       kernel.Num `json:"qty,omitempty"`
	UnitCost  kernel.Num `json:"unit_cost,omitempty"`
	ActualQty kernel.Num `json:"actual_qty,omitempty"`
}

type WarehouseView struct {
	ID         string  `json:"id"`
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Address    string  `json:"address"`
	Active     bool    `json:"active"`
	StockValue float64 `json:"stock_value"`
	SKUCount   int     `json:"sku_count"`
}

type ItemFields map[string]string

func (f *ItemFields) Scan(v any) error {
	text, _ := v.(string)
	return json.Unmarshal([]byte(text), f)
}

type ItemView struct {
	ID       string     `json:"id"`
	Code     string     `json:"code"`
	Name     string     `json:"name"`
	Unit     string     `json:"unit"`
	Barcode  string     `json:"barcode"`
	Cost     int64      `json:"cost"`
	Price    int64      `json:"price"`
	MinStock float64    `json:"min_stock"`
	Fields   ItemFields `json:"fields"`
	Note     string     `json:"note"`
	Active   bool       `json:"active"`
	Category *string    `json:"category"`
	OnHand   float64    `json:"on_hand"`
	Image    string     `json:"image,omitempty"`
}
type ItemDetail struct {
	ItemView
	Balances []domain.Balance `json:"balances"`
	Ledger   []LedgerEntry    `json:"ledger"`
}
type LedgerEntry struct {
	ID            int64                `json:"id"`
	ItemID        string               `json:"item_id"`
	WarehouseID   string               `json:"warehouse_id"`
	DocumentID    *string              `json:"document_id"`
	Delta         float64              `json:"delta"`
	BalanceAfter  float64              `json:"balance_after"`
	UnitCost      int64                `json:"unit_cost"`
	OccurredAt    string               `json:"occurred_at"`
	Reversal      bool                 `json:"reversal"`
	Number        *string              `json:"number"`
	Type          *domain.DocumentType `json:"type"`
	Reason        *string              `json:"reason"`
	WarehouseName string               `json:"warehouse_name"`
}

type DocumentRow struct {
	ID              string              `json:"id"`
	Type            domain.DocumentType `json:"type"`
	Number          string              `json:"number"`
	Status          domain.Status       `json:"status"`
	Reason          string              `json:"reason"`
	Note            string              `json:"note"`
	Ref             string              `json:"ref"`
	OccurredAt      string              `json:"occurred_at"`
	Total           int64               `json:"total"`
	Paid            int64               `json:"paid"`
	WarehouseName   string              `json:"warehouse_name"`
	ToWarehouseName *string             `json:"to_warehouse_name"`
	SupplierName    *string             `json:"supplier_name"`
	LineCount       int                 `json:"line_count"`
	TotalQty        float64             `json:"total_qty"`
}
type DocumentHead struct {
	ID              string              `json:"id"`
	Type            domain.DocumentType `json:"type"`
	Number          string              `json:"number"`
	Status          domain.Status       `json:"status"`
	WarehouseID     string              `json:"warehouse_id"`
	ToWarehouseID   *string             `json:"to_warehouse_id"`
	SupplierID      *string             `json:"supplier_id"`
	Reason          string              `json:"reason"`
	Note            string              `json:"note"`
	Ref             string              `json:"ref"`
	OccurredAt      string              `json:"occurred_at"`
	Subtotal        int64               `json:"subtotal"`
	Discount        int64               `json:"discount"`
	Total           int64               `json:"total"`
	Paid            int64               `json:"paid"`
	CreatedAt       string              `json:"created_at"`
	CompletedAt     *string             `json:"completed_at"`
	CancelledAt     *string             `json:"cancelled_at"`
	WarehouseName   string              `json:"warehouse_name"`
	ToWarehouseName *string             `json:"to_warehouse_name"`
	SupplierName    *string             `json:"supplier_name"`
	SupplierCode    *string             `json:"supplier_code"`
}
type DocumentView struct {
	DocumentHead
	Lines []DocumentLine `json:"lines"`
}
type DocumentLine struct {
	ID          int64    `json:"id"`
	DocumentID  string   `json:"document_id"`
	ItemID      string   `json:"item_id"`
	Qty         float64  `json:"qty"`
	UnitCost    int64    `json:"unit_cost"`
	BookQty     *float64 `json:"book_qty"`
	ActualQty   *float64 `json:"actual_qty"`
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Unit        string   `json:"unit"`
	CurrentCost int64    `json:"current_cost"`
	Stock       float64  `json:"stock"`
	Image       string   `json:"image,omitempty"`
}

type StockLevel struct {
	ID       string  `json:"id"`
	Code     string  `json:"code"`
	Name     string  `json:"name"`
	Unit     string  `json:"unit"`
	Cost     int64   `json:"cost"`
	Price    int64   `json:"price"`
	MinStock float64 `json:"min_stock"`
	Category *string `json:"category"`
	Qty      float64 `json:"qty"`
}
type StockRow struct {
	StockLevel
	Value        int64              `json:"value"`
	Low          bool               `json:"low"`
	PerWarehouse map[string]float64 `json:"per_warehouse"`
	Image        string             `json:"image,omitempty"`
	Barcode      string             `json:"-"`
}

type Overview struct {
	StockValue int64           `json:"stock_value"`
	StockQty   float64         `json:"stock_qty"`
	SKUTotal   int             `json:"sku_total"`
	SKULow     int             `json:"sku_low"`
	SKUOut     int             `json:"sku_out"`
	Payable    int64           `json:"payable"`
	Drafts     int             `json:"drafts"`
	Flows      []Flow          `json:"flows"`
	Top        []TopItem       `json:"top"`
	Low        []StockRow      `json:"low"`
	Recent     []DocumentRow   `json:"recent"`
	Warehouses []WarehouseView `json:"warehouses"`
}
type Flow struct {
	Day      string  `json:"day"`
	InValue  float64 `json:"in_value"`
	OutValue float64 `json:"out_value"`
}
type TopItem struct {
	Code string  `json:"code"`
	Name string  `json:"name"`
	Unit string  `json:"unit"`
	Qty  float64 `json:"qty"`
}

type DocumentFilter struct {
	Type, Status, Warehouse, Supplier, Reason, From, To, Query string
	Limit                                                      int
}
type StockFilter struct {
	Warehouse, Category, Query, State string // State: in, low or out
}

// PictureInput is a picture as a data URL. An empty one takes the picture away.
type PictureInput struct {
	Data string `json:"data"`
}
