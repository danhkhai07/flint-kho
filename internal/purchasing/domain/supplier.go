// Package domain holds the rules about suppliers and what the shop owes them.
package domain

import "flintsoftware.vn/flint-kho/internal/kernel"

type Supplier struct {
	ID, Code, Name, Contact, Phone, Email, TaxCode, Address, Note string
	OpeningPayable                                                int64 // owed before the shop started using the program
	Active                                                        bool
	CreatedAt                                                     string
}

// Payment is money given to a supplier. One that was paid together with a receipt belongs to that document.
type Payment struct {
	ID         string  `json:"id"`
	SupplierID string  `json:"supplier_id"`
	DocumentID *string `json:"document_id"`
	Amount     int64   `json:"amount"`
	Method     string  `json:"method"`
	Note       string  `json:"note"`
	OccurredAt string  `json:"occurred_at"`
	Cancelled  bool    `json:"cancelled"`
}

func NewPayment(supplierID string, amount kernel.Num, method, note string) (Payment, error) {
	var f kernel.Fields
	p := Payment{ID: kernel.NewID(), SupplierID: supplierID, OccurredAt: kernel.Now()}
	p.Amount = f.Money(amount, "Số tiền")
	if f.Err == nil && p.Amount == 0 {
		f.Err = kernel.Invalid("Nhập số tiền.")
	}
	p.Method, p.Note = f.Text(method, "method", 60), f.Text(note, "note", 300)
	return p, f.Err
}

// Cancel undoes a payment typed by mistake.
func (p *Payment) Cancel() error {
	if p.Cancelled {
		return kernel.Invalid("Khoản trả này đã hủy.")
	}
	if p.DocumentID != nil {
		return kernel.Invalid("Khoản này trả cùng phiếu nhập, hãy hủy phiếu nhập.")
	}
	p.Cancelled = true
	return nil
}
