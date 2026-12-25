// Package domain holds the rules of the warehouse: documents, stock cards and average cost.
// It is plain Go without a database or a web server, so each rule can be read and tested by itself.
package domain

import (
	"slices"

	"flintsoftware.vn/flint-kho/internal/kernel"
)

type DocumentType string

const (
	Receipt        DocumentType = "receipt"
	Issue          DocumentType = "issue"
	Transfer       DocumentType = "transfer"
	Count          DocumentType = "count"
	SupplierReturn DocumentType = "supplier_return"
)

var DocumentTypes = []DocumentType{Receipt, Issue, Transfer, Count, SupplierReturn}

func (t DocumentType) Valid() bool       { return slices.Contains(DocumentTypes, t) }
func (t DocumentType) HasSupplier() bool { return t == Receipt || t == SupplierReturn }

type Status string

const (
	Draft     Status = "draft"
	Completed Status = "completed"
	Cancelled Status = "cancelled"
)

var Statuses = []Status{Draft, Completed, Cancelled}

// Document is a warehouse slip with its lines. It goes from draft to completed to cancelled, and only a draft can change.
type Document struct {
	ID            string
	Type          DocumentType
	Number        string
	Status        Status
	WarehouseID   string
	ToWarehouseID *string // transfers
	SupplierID    *string // receipts and supplier returns
	Reason        string  // issues
	Note, Ref     string
	OccurredAt    string
	Subtotal      int64
	Discount      int64
	Total         int64
	Paid          int64
	CreatedAt     string
	CompletedAt   *string
	CancelledAt   *string
	Lines         []Line
}

type Line struct {
	ID         int64
	ItemID     string
	Qty        float64
	UnitCost   int64
	BookQty    *float64 // counts: what the books said when the count was completed
	ActualQty  *float64 // counts: what was on the shelf
	CostBefore *int64   // receipts: average cost before and after, so that cancelling can put the old one back
	CostAfter  *int64
}

// Terms is what a person fills in on a slip. The references have been looked up already.
type Terms struct {
	WarehouseID   string
	ToWarehouseID *string
	SupplierID    *string
	Reason        string
	Note, Ref     string
	OccurredAt    string
	Discount      kernel.Num
	Paid          kernel.Num
	Lines         []LineTerms
}
type LineTerms struct {
	Item      *ItemRef // nil when the item does not exist
	Qty       kernel.Num
	UnitCost  kernel.Num
	ActualQty kernel.Num
}
type ItemRef struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
	Cost int64  `json:"cost"`
}

const maxLines = 500

// Revise fills in a draft and works out its amounts.
func (d *Document) Revise(t Terms, p kernel.Precision) error {
	if d.Status != Draft {
		return kernel.Invalid("Chỉ sửa được phiếu tạm.")
	}
	if d.Type == Transfer && (t.ToWarehouseID == nil || *t.ToWarehouseID == t.WarehouseID) {
		return kernel.Invalid("Chọn kho nhận khác kho xuất.")
	}
	if d.Type.HasSupplier() && t.SupplierID == nil {
		return kernel.Invalid("Chọn nhà cung cấp.")
	}
	if d.Type == Issue && t.Reason == "" {
		return kernel.Invalid("Chọn lý do xuất.")
	}
	if len(t.Lines) == 0 {
		return kernel.Invalid("Thêm ít nhất một dòng hàng.")
	}
	if len(t.Lines) > maxLines {
		return kernel.Invalid("Tối đa %d dòng mỗi phiếu.", maxLines)
	}
	seen := map[string]bool{}
	lines := make([]Line, len(t.Lines))
	var subtotal int64
	for i, lt := range t.Lines {
		if lt.Item == nil {
			return kernel.Invalid("Dòng %d: hàng không tồn tại.", i+1)
		}
		if seen[lt.Item.ID] {
			return kernel.Invalid("%s bị lặp, gộp thành một dòng.", lt.Item.Code)
		}
		seen[lt.Item.ID] = true
		line, err := d.line(lt, p)
		if err != nil {
			return err
		}
		lines[i] = line
		worth, err := kernel.Worth(line.Qty*float64(line.UnitCost), lt.Item.Code)
		if err != nil {
			return err
		}
		subtotal += worth
	}
	var discount, paid int64
	if d.Type == Receipt {
		var f kernel.Fields
		discount = min(f.Money(t.Discount, "Chiết khấu"), subtotal)
		paid = min(f.Money(t.Paid, "Tiền trả NCC"), subtotal-discount)
		if f.Err != nil {
			return f.Err
		}
	}
	var f kernel.Fields
	note, ref := f.Text(t.Note, "note", 1000), f.Text(t.Ref, "ref", 80)
	if f.Err != nil {
		return f.Err
	}
	d.WarehouseID, d.Note, d.Ref, d.OccurredAt = t.WarehouseID, note, ref, t.OccurredAt
	d.ToWarehouseID, d.SupplierID, d.Reason = nil, nil, ""
	switch {
	case d.Type == Transfer:
		d.ToWarehouseID = t.ToWarehouseID
	case d.Type == Issue:
		d.Reason = t.Reason
	case d.Type.HasSupplier():
		d.SupplierID = t.SupplierID
	}
	d.Lines, d.Subtotal, d.Discount, d.Total, d.Paid = lines, subtotal, discount, subtotal-discount, paid
	return nil
}

func (d *Document) line(t LineTerms, p kernel.Precision) (Line, error) {
	line := Line{ItemID: t.Item.ID, UnitCost: t.Item.Cost}
	var err error
	if d.Type == Count {
		actual, err := t.ActualQty.QuantityOrZero(t.Item.Code, p)
		line.ActualQty = &actual
		return line, err
	}
	if d.Type.HasSupplier() {
		// Who may not see costs sends a draft back without them: its prices stay.
		if i := slices.IndexFunc(d.Lines, func(l Line) bool { return l.ItemID == t.Item.ID }); i >= 0 && !t.UnitCost.Filled() {
			line.UnitCost = d.Lines[i].UnitCost
		} else if line.UnitCost, err = t.UnitCost.Money(t.Item.Code + " đơn giá"); err != nil {
			return line, err
		}
	}
	line.Qty, err = t.Qty.Quantity(t.Item.Code, p)
	return line, err
}

func (d *Document) ItemIDs() []string {
	out := make([]string, len(d.Lines))
	for i, l := range d.Lines {
		out[i] = l.ItemID
	}
	return out
}

// Complete moves the goods on their stock cards and settles the amounts that depend on today's stock and cost.
func (d *Document) Complete(cards Cards, now string) error {
	if d.Status != Draft {
		return kernel.Invalid("Phiếu đã được xử lý.")
	}
	// A discount on the whole receipt lowers the cost of every line.
	paidShare := 1.0
	if d.Subtotal > 0 {
		paidShare = float64(d.Total) / float64(d.Subtotal)
	}
	var value float64
	for i := range d.Lines {
		line, card := &d.Lines[i], cards[d.Lines[i].ItemID]
		var err error
		switch d.Type {
		case Receipt:
			before, unitCost := card.Cost, float64(line.UnitCost)*paidShare
			card.AverageIn(line.Qty, unitCost)
			after := card.Cost
			line.CostBefore, line.CostAfter = &before, &after
			err = card.move(d.WarehouseID, line.Qty, kernel.Round(unitCost), d.OccurredAt, false)
		case SupplierReturn:
			err = card.move(d.WarehouseID, -line.Qty, card.Cost, d.OccurredAt, false)
		case Issue:
			line.UnitCost = card.Cost
			err = card.move(d.WarehouseID, -line.Qty, card.Cost, d.OccurredAt, false)
		case Transfer:
			line.UnitCost = card.Cost
			if err = card.move(d.WarehouseID, -line.Qty, card.Cost, d.OccurredAt, false); err == nil {
				err = card.move(*d.ToWarehouseID, line.Qty, card.Cost, d.OccurredAt, false)
			}
		case Count:
			book := card.At(d.WarehouseID)
			line.BookQty, line.UnitCost = &book, card.Cost
			if line.Qty = card.policy.Precision.Round(*line.ActualQty - book); line.Qty != 0 {
				err = card.move(d.WarehouseID, line.Qty, card.Cost, d.OccurredAt, false)
			}
		}
		if err != nil {
			return err
		}
		worth := line.Qty * float64(line.UnitCost)
		if _, err := kernel.Worth(worth, card.Item.Code); err != nil {
			return err
		}
		value += worth
	}
	if !d.Type.HasSupplier() {
		d.Subtotal = kernel.Round(value)
		d.Total = d.Subtotal
	}
	d.Status, d.CompletedAt = Completed, &now
	return nil
}

// Cancel puts the goods back. moves are the stock movements the document made, newest first.
func (d *Document) Cancel(cards Cards, moves []Movement, now string) error {
	if d.Status == Cancelled {
		return kernel.Invalid("Phiếu đã hủy.")
	}
	if d.Status == Completed {
		for _, m := range moves {
			card := cards[m.ItemID]
			switch {
			case d.Type == Receipt:
				line := d.Lines[slices.IndexFunc(d.Lines, func(l Line) bool { return l.ItemID == m.ItemID })]
				// Nothing came in since: take the old cost back. Otherwise take this receipt out of the average.
				if line.CostBefore != nil && line.CostAfter != nil && card.Cost == *line.CostAfter && !m.ReceivedSince {
					card.SetCost(*line.CostBefore)
				} else {
					card.AverageOut(m.Delta, m.UnitCost, line.CostBefore)
				}
			case m.Delta < 0 && d.Type != Transfer: // goods come back at the cost they left with
				card.AverageIn(-m.Delta, float64(m.UnitCost))
			case d.Type == Count && m.Delta > 0: // goods that a count found never were there
				card.AverageOut(m.Delta, m.UnitCost, nil)
			}
			if err := card.move(m.WarehouseID, -m.Delta, m.UnitCost, now, true); err != nil {
				return err
			}
		}
	}
	d.Status, d.CancelledAt = Cancelled, &now
	return nil
}

func (d *Document) CanDelete() error {
	if d == nil || d.Status != Draft {
		return kernel.Invalid("Chỉ xóa được phiếu tạm, phiếu đã hoàn thành thì hủy.")
	}
	return nil
}
