// Package app holds the use cases of the warehouse: each public method is one thing a person can do.
package app

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"flintsoftware.vn/flint-kho/internal/inventory/domain"
	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/events"
)

type Service struct {
	Store
	Reports
	Pictures  Pictures // nil in modules without pictures
	Suppliers Suppliers
	Events    *events.Bus
	Config    *config.Live
}

func (s *Service) policy() domain.Policy {
	return domain.Policy{Precision: s.Config.Get().QuantityDecimals, AllowNegative: s.Config.Get().AllowNegativeStock}
}

func isOn(flag *bool) bool { return flag == nil || *flag }

// ---------- warehouses and items ----------

// SaveWarehouse adds a warehouse, or changes the one with this id.
func (s *Service) SaveWarehouse(ctx context.Context, id string, in WarehouseInput) (string, error) {
	err := s.Tx(ctx, func(ctx context.Context) error {
		var f kernel.Fields
		w := domain.Warehouse{ID: id, Active: isOn(in.Active)}
		w.Name = f.Required(in.Name, "tên kho", 200)
		w.Code = f.Text(in.Code, "code", 30)
		w.Address = f.Text(in.Address, "address", 300)
		if f.Err != nil {
			return f.Err
		}
		isNew := id == ""
		if isNew {
			id = kernel.NewID()
			w.ID = id
		} else {
			old, err := s.Warehouse(ctx, id)
			if err != nil {
				return err
			}
			if old == nil {
				return kernel.NotFound("kho")
			}
			w.Code = cmp.Or(w.Code, old.Code)
		}
		if err := s.settleCode(ctx, &w.Code, w.ID, s.NextWarehouseCode, s.WarehouseCodeTaken); err != nil {
			return err
		}
		if !isNew && !w.Active {
			holds, err := s.WarehouseHoldsStock(ctx, id)
			if err != nil {
				return err
			}
			if err := w.CanClose(holds); err != nil {
				return err
			}
		}
		return s.Store.SaveWarehouse(ctx, w, isNew)
	})
	return id, err
}

// settleCode gives out the next code when none was typed and refuses one that is in use.
func (s *Service) settleCode(ctx context.Context, code *string, id string, next func(context.Context) (string, error),
	taken func(ctx context.Context, code, exceptID string) (bool, error)) (err error) {
	if *code == "" {
		if *code, err = next(ctx); err != nil {
			return err
		}
	}
	used, err := taken(ctx, *code, id)
	if err == nil && used {
		err = kernel.Invalid("Mã %s đã tồn tại.", *code)
	}
	return err
}

func (s *Service) SaveItem(ctx context.Context, id string, in ItemInput) (string, error) {
	err := s.Tx(ctx, func(ctx context.Context) error {
		var f kernel.Fields
		item := domain.Item{ID: id, Active: isOn(in.Active), Fields: map[string]string{}, CreatedAt: kernel.Now()}
		item.Name = f.Required(in.Name, "tên "+s.Config.Get().Labels.ItemShort, 200)
		item.Unit = f.Required(in.Unit, "đơn vị tính", 30)
		item.Code = f.Text(in.Code, "code", 40)
		category := f.Text(in.Category, "category", 80)
		item.Barcode = f.Text(in.Barcode, "barcode", 60)
		item.Price = f.Money(in.Price, "Giá bán")
		item.Note = f.Text(in.Note, "note", 1000)
		item.Cost = f.Money(in.Cost, "Giá vốn")
		if f.Err != nil {
			return f.Err
		}
		var err error
		if item.MinStock, err = in.MinStock.Or(0).QuantityOrZero("Định mức tồn", s.Config.Get().QuantityDecimals); err != nil {
			return err
		}
		for _, field := range s.Config.Get().ItemFields {
			value, _ := in.Fields[field.ID].(string)
			item.Fields[field.ID] = kernel.Clip(value, 200)
		}
		isNew := id == ""
		if isNew {
			id = kernel.NewID()
			item.ID = id
		} else {
			old, err := s.Item(ctx, id)
			if err != nil {
				return err
			}
			if old == nil {
				return kernel.NotFound("")
			}
			item.Code, item.Cost = cmp.Or(item.Code, old.Code), old.Cost // only receipts change the cost of an existing item
			if !item.Active {
				holds, err := s.ItemHoldsStock(ctx, id)
				if err != nil {
					return err
				}
				if err := item.CanRetire(old.Active, holds); err != nil {
					return err
				}
			}
		}
		if err := s.settleCode(ctx, &item.Code, item.ID, s.NextItemCode, s.ItemCodeTaken); err != nil {
			return err
		}
		if category != "" {
			categoryID, err := s.CategoryID(ctx, category)
			if err != nil {
				return err
			}
			item.CategoryID = &categoryID
		}
		return s.Store.SaveItem(ctx, item, isNew)
	})
	return id, err
}

// ---------- documents ----------

// SaveDocument writes a draft, new or existing, and completes it when asked.
func (s *Service) SaveDocument(ctx context.Context, id string, in DocumentInput) (string, error) {
	err := s.Tx(ctx, func(ctx context.Context) error {
		doc := &domain.Document{Type: in.Type, Status: domain.Draft}
		isNew := id == ""
		if !isNew {
			var err error
			if doc, err = s.loadDocument(ctx, id); err != nil {
				return err
			}
			if doc.Status != domain.Draft {
				return kernel.Invalid("Chỉ sửa được phiếu tạm.")
			}
		}
		if !doc.Type.Valid() {
			return kernel.Invalid("Loại phiếu không hợp lệ.")
		}
		terms, err := s.lookUp(ctx, doc.Type, in)
		if err != nil {
			return err
		}
		if err := doc.Revise(terms, s.Config.Get().QuantityDecimals); err != nil {
			return err
		}
		if isNew {
			id = kernel.NewID()
			doc.ID, doc.CreatedAt = id, kernel.Now()
			if doc.Number, err = s.NextDocumentNumber(ctx, doc.Type); err != nil {
				return err
			}
		}
		if err := s.Store.SaveDocument(ctx, doc, isNew); err != nil {
			return err
		}
		if in.Complete {
			return s.CompleteDocument(ctx, id)
		}
		return nil
	})
	return id, err
}

// lookUp turns the ids in a request into things that exist. What is missing stays empty and is refused by the document.
func (s *Service) lookUp(ctx context.Context, t domain.DocumentType, in DocumentInput) (domain.Terms, error) {
	terms := domain.Terms{Note: in.Note, Ref: in.Ref, OccurredAt: kernel.StampOr(in.OccurredAt), Discount: in.Discount, Paid: in.Paid}
	open := func(id string) (*string, error) {
		w, err := s.Warehouse(ctx, id)
		if err != nil || w == nil || !w.Active {
			return nil, err
		}
		return &w.ID, nil
	}
	from, err := open(in.WarehouseID)
	if err != nil {
		return terms, err
	}
	if from == nil {
		return terms, kernel.Invalid("Chọn kho.")
	}
	terms.WarehouseID = *from
	if t == domain.Transfer {
		if terms.ToWarehouseID, err = open(in.ToWarehouseID); err != nil {
			return terms, err
		}
	}
	if t.HasSupplier() {
		found, err := s.Suppliers.Exists(ctx, in.SupplierID)
		if err != nil {
			return terms, err
		}
		if found {
			terms.SupplierID = &in.SupplierID
		}
	}
	if slices.ContainsFunc(s.Config.Get().IssueReasons, func(r config.Option) bool { return r.ID == in.Reason }) {
		terms.Reason = in.Reason
	}
	ids := make([]string, len(in.Lines))
	for i, l := range in.Lines {
		ids[i] = l.ItemID
	}
	items, err := s.ItemRefs(ctx, ids)
	if err != nil {
		return terms, err
	}
	for _, l := range in.Lines {
		line := domain.LineTerms{Qty: l.Qty, UnitCost: l.UnitCost, ActualQty: l.ActualQty}
		if item, ok := items[l.ItemID]; ok {
			line.Item = &item
		}
		terms.Lines = append(terms.Lines, line)
	}
	return terms, nil
}

func (s *Service) loadDocument(ctx context.Context, id string) (*domain.Document, error) {
	doc, err := s.Document(ctx, id)
	if err == nil && doc == nil {
		err = kernel.NotFound("phiếu")
	}
	return doc, err
}

func (s *Service) CompleteDocument(ctx context.Context, id string) error {
	return s.Tx(ctx, func(ctx context.Context) error {
		doc, err := s.loadDocument(ctx, id)
		if err != nil {
			return err
		}
		if doc.Status == domain.Draft {
			for _, warehouseID := range []*string{&doc.WarehouseID, doc.ToWarehouseID} {
				if warehouseID == nil {
					continue
				}
				w, err := s.Warehouse(ctx, *warehouseID)
				if err != nil {
					return err
				}
				if !w.Active {
					return kernel.Invalid("%s đã ngừng sử dụng, sửa phiếu để chọn kho khác.", w.Name)
				}
			}
		}
		cards, err := s.Cards(ctx, doc.ItemIDs(), s.policy())
		if err != nil {
			return err
		}
		if err := doc.Complete(cards, kernel.Now()); err != nil {
			return err
		}
		return s.settle(ctx, doc, cards, domain.DocumentCompleted{Document: doc})
	})
}

func (s *Service) CancelDocument(ctx context.Context, id string) error {
	return s.Tx(ctx, func(ctx context.Context) error {
		doc, err := s.loadDocument(ctx, id)
		if err != nil {
			return err
		}
		cards, err := s.Cards(ctx, doc.ItemIDs(), s.policy())
		if err != nil {
			return err
		}
		moves, err := s.Movements(ctx, id)
		if err != nil {
			return err
		}
		wasCompleted := doc.Status == domain.Completed
		if err := doc.Cancel(cards, moves, kernel.Now()); err != nil {
			return err
		}
		return s.settle(ctx, doc, cards, domain.DocumentCancelled{Document: doc, WasCompleted: wasCompleted})
	})
}

// settle stores a document together with the stock it moved, then tells the other domains.
func (s *Service) settle(ctx context.Context, doc *domain.Document, cards domain.Cards, event any) error {
	if err := s.Store.SaveDocument(ctx, doc, false); err != nil {
		return err
	}
	if err := s.SaveCards(ctx, cards, doc.ID); err != nil {
		return err
	}
	return s.Events.Publish(ctx, event)
}

func (s *Service) DeleteDocument(ctx context.Context, id string) error {
	return s.Tx(ctx, func(ctx context.Context) error {
		doc, err := s.Document(ctx, id)
		if err != nil {
			return err
		}
		if err := doc.CanDelete(); err != nil {
			return err
		}
		return s.Store.DeleteDocument(ctx, id)
	})
}

// TakeBack is goods that move without a warehouse document, because another domain has a document of its own.
type TakeBack struct {
	WarehouseID string
	OccurredAt  string
	Undo        bool
	Lines       []TakeBackLine
}
type TakeBackLine struct {
	ItemID   string
	Qty      float64
	UnitCost int64
}

// TakeBack answers with the lines it added to the stock cards, so that the caller can tell later where they came from.
func (s *Service) TakeBack(ctx context.Context, in TakeBack) (ledgerIDs []int64, err error) {
	err = s.Tx(ctx, func(ctx context.Context) error {
		ids := make([]string, len(in.Lines))
		for i, l := range in.Lines {
			ids[i] = l.ItemID
		}
		cards, err := s.Cards(ctx, ids, s.policy())
		if err != nil {
			return err
		}
		for _, l := range in.Lines {
			if err := cards[l.ItemID].TakeBack(in.WarehouseID, l.Qty, l.UnitCost, in.OccurredAt, in.Undo); err != nil {
				return err
			}
		}
		ledgerIDs, err = s.SaveMovements(ctx, cards, ids)
		return err
	})
	return ledgerIDs, err
}

// ---------- pictures ----------

var isPicture = regexp.MustCompile(`^data:image/(png|jpeg|webp);base64,[A-Za-z0-9+/=]+$`)

func (s *Service) SavePicture(ctx context.Context, itemID, data string) error {
	return s.Tx(ctx, func(ctx context.Context) error {
		item, err := s.Item(ctx, itemID)
		if err != nil {
			return err
		}
		if item == nil {
			return kernel.NotFound("")
		}
		if data != "" && !isPicture.MatchString(data) {
			return kernel.Invalid("Ảnh phải là PNG, JPG hoặc WebP.")
		}
		if len(data) > 300_000 {
			return kernel.Invalid("Ảnh quá lớn.")
		}
		return s.Pictures.SavePicture(ctx, itemID, data)
	})
}

// Images returns the pictures by item. Without pictures it is empty, which is fine to look things up in.
func (s *Service) Images(ctx context.Context) (map[string]string, error) {
	if s.Pictures == nil {
		return nil, nil
	}
	return s.Pictures.Pictures(ctx)
}

// ---------- reports ----------

// Overview gathers the figures of the first page for the last 30 days. Days start at midnight in the shop, not in UTC.
func (s *Service) Overview(ctx context.Context) (*Overview, error) {
	offset := time.Duration(s.Config.Get().UTCOffsetMinutes) * time.Minute
	since := kernel.Stamp(time.Now().UTC().Add(offset).Truncate(24*time.Hour).AddDate(0, 0, -29).Add(-offset))
	var out Overview
	value, qty, err := s.StockTotals(ctx)
	if err != nil {
		return nil, err
	}
	out.StockValue, out.StockQty = kernel.Round(value), qty
	rows, err := s.Stock(ctx, StockFilter{})
	if err != nil {
		return nil, err
	}
	out.SKUTotal, out.Low = len(rows), []StockRow{}
	for _, r := range rows {
		if r.Qty <= 0 {
			out.SKUOut++
		} else if r.Low {
			out.SKULow++
		}
		if r.Low {
			out.Low = append(out.Low, r)
		}
	}
	slices.SortStableFunc(out.Low, func(a, b StockRow) int { return cmp.Compare(a.Qty, b.Qty) })
	out.Low = out.Low[:min(8, len(out.Low))]
	if out.Payable, err = s.Suppliers.TotalPayable(ctx); err != nil {
		return nil, err
	}
	if out.Drafts, err = s.Drafts(ctx); err != nil {
		return nil, err
	}
	if out.Flows, err = s.Flows(ctx, since, s.Config.Get().UTCOffsetMinutes); err != nil {
		return nil, err
	}
	if out.Top, err = s.TopIssued(ctx, since); err != nil {
		return nil, err
	}
	if out.Recent, err = s.Documents(ctx, DocumentFilter{Limit: 8}); err != nil {
		return nil, err
	}
	out.Warehouses, err = s.Warehouses(ctx)
	return &out, err
}

// StockCSV is the stock list as a file that Excel opens with the accents intact.
func (s *Service) StockCSV(ctx context.Context, f StockFilter) (string, error) {
	warehouses, err := s.Warehouses(ctx)
	if err != nil {
		return "", err
	}
	rows, err := s.Stock(ctx, f)
	if err != nil {
		return "", err
	}
	head := []any{"Mã", "Tên", "Nhóm", "ĐVT"}
	for _, w := range warehouses {
		head = append(head, w.Name)
	}
	lines := []string{kernel.CSVRow(append(head, "Tổng tồn", "Giá vốn", "Giá trị tồn", "Định mức")...)}
	for _, r := range rows {
		category := ""
		if r.Category != nil {
			category = *r.Category
		}
		cells := []any{r.Code, r.Name, category, r.Unit}
		for _, w := range warehouses {
			cells = append(cells, r.PerWarehouse[w.ID])
		}
		lines = append(lines, kernel.CSVRow(append(cells, r.Qty, r.Cost, r.Value, r.MinStock)...))
	}
	return "\uFEFF" + strings.Join(lines, "\n"), nil
}
