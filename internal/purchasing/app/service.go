// Package app holds the use cases around suppliers: keeping their details, paying them, seeing what is owed.
package app

import (
	"cmp"
	"context"

	inventory "flintsoftware.vn/flint-kho/internal/inventory/app"
	stock "flintsoftware.vn/flint-kho/internal/inventory/domain"
	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/events"
	"flintsoftware.vn/flint-kho/internal/purchasing/domain"
)

type SupplierInput struct {
	Code           string     `json:"code,omitempty"`
	Name           string     `json:"name"`
	Contact        string     `json:"contact,omitempty"`
	Phone          string     `json:"phone,omitempty"`
	Email          string     `json:"email,omitempty"`
	TaxCode        string     `json:"tax_code,omitempty"`
	Address        string     `json:"address,omitempty"`
	Note           string     `json:"note,omitempty"`
	OpeningPayable kernel.Num `json:"opening_payable,omitempty"`
	Active         *bool      `json:"active,omitempty"`
}
type PaymentInput struct {
	Amount kernel.Num `json:"amount"`
	Method string     `json:"method,omitempty"`
	Note   string     `json:"note,omitempty"`
}

type SupplierView struct {
	ID             string  `json:"id"`
	Code           string  `json:"code"`
	Name           string  `json:"name"`
	Contact        string  `json:"contact"`
	Phone          string  `json:"phone"`
	Email          string  `json:"email"`
	TaxCode        string  `json:"tax_code"`
	Address        string  `json:"address"`
	Note           string  `json:"note"`
	OpeningPayable int64   `json:"opening_payable"`
	Active         bool    `json:"active"`
	CreatedAt      string  `json:"created_at"`
	Payable        int64   `json:"payable"`
	Purchased      int64   `json:"purchased"`
	LastActivity   *string `json:"last_activity"`
}
type SupplierDetail struct {
	SupplierView
	Documents []inventory.DocumentRow `json:"documents"`
	Payments  []PaymentView           `json:"payments"`
}
type PaymentView struct {
	domain.Payment
	Number *string `json:"number"`
}

type Store interface {
	Tx(ctx context.Context, fn func(ctx context.Context) error) error
	SupplierCode(ctx context.Context, id string) (string, error) // empty when there is no such supplier
	SaveSupplier(ctx context.Context, s domain.Supplier, isNew bool) error
	NextSupplierCode(ctx context.Context) (string, error)
	SupplierCodeTaken(ctx context.Context, code, exceptID string) (bool, error)
	Payment(ctx context.Context, supplierID, id string) (*domain.Payment, error)
	SavePayment(ctx context.Context, p domain.Payment) error
	CancelPaymentsOf(ctx context.Context, documentID string) error

	Suppliers(ctx context.Context) ([]SupplierView, error)
	SupplierView(ctx context.Context, id string) (*SupplierView, error)
	Payments(ctx context.Context, supplierID string) ([]PaymentView, error)
	TotalPayable(ctx context.Context) (int64, error)
}

// Documents is what this domain asks of the warehouse.
type Documents interface {
	Documents(ctx context.Context, f inventory.DocumentFilter) ([]inventory.DocumentRow, error)
}

type Service struct {
	Store
	Documents Documents
	Config    *config.Live
}

// Listen keeps payments in step with receipts: money paid on the spot is booked when a receipt is completed,
// and taken back when the receipt is cancelled.
func (s *Service) Listen(bus *events.Bus) {
	events.On(bus, func(ctx context.Context, e stock.DocumentCompleted) error {
		d := e.Document
		if d.Type != stock.Receipt || d.Paid == 0 {
			return nil
		}
		return s.SavePayment(ctx, domain.Payment{ID: kernel.NewID(), SupplierID: *d.SupplierID, DocumentID: &d.ID, Amount: d.Paid,
			Method: s.Config.Get().PaymentMethods[0], Note: "Thanh toán khi nhập " + d.Number, OccurredAt: d.OccurredAt})
	})
	events.On(bus, func(ctx context.Context, e stock.DocumentCancelled) error {
		if !e.WasCompleted {
			return nil
		}
		return s.CancelPaymentsOf(ctx, e.Document.ID)
	})
}

func (s *Service) Exists(ctx context.Context, id string) (bool, error) {
	code, err := s.SupplierCode(ctx, id)
	return code != "", err
}

func (s *Service) SaveSupplier(ctx context.Context, id string, in SupplierInput) (string, error) {
	err := s.Tx(ctx, func(ctx context.Context) error {
		var f kernel.Fields
		x := domain.Supplier{ID: id, Active: in.Active == nil || *in.Active, CreatedAt: kernel.Now()}
		x.Name = f.Required(in.Name, "tên nhà cung cấp", 200)
		x.Code = f.Text(in.Code, "code", 40)
		x.Contact = f.Text(in.Contact, "contact", 120)
		x.Phone = f.Text(in.Phone, "phone", 60)
		x.Email = f.Text(in.Email, "email", 160)
		x.TaxCode = f.Text(in.TaxCode, "tax_code", 40)
		x.Address = f.Text(in.Address, "address", 300)
		x.Note = f.Text(in.Note, "note", 1000)
		x.OpeningPayable = f.Money(in.OpeningPayable, "Nợ đầu kỳ")
		if f.Err != nil {
			return f.Err
		}
		isNew := id == ""
		var err error
		if isNew {
			id = kernel.NewID()
			x.ID = id
			if x.Code == "" {
				if x.Code, err = s.NextSupplierCode(ctx); err != nil {
					return err
				}
			}
		} else {
			old, err := s.SupplierCode(ctx, id)
			if err != nil {
				return err
			}
			if old == "" {
				return kernel.NotFound("")
			}
			x.Code = cmp.Or(x.Code, old)
		}
		taken, err := s.SupplierCodeTaken(ctx, x.Code, id)
		if err != nil {
			return err
		}
		if taken {
			return kernel.Invalid("Mã %s đã tồn tại.", x.Code)
		}
		return s.Store.SaveSupplier(ctx, x, isNew)
	})
	return id, err
}

func (s *Service) SupplierDetail(ctx context.Context, id string) (*SupplierDetail, error) {
	view, err := s.SupplierView(ctx, id)
	if err != nil {
		return nil, err
	}
	if view == nil {
		return nil, kernel.NotFound("")
	}
	out := &SupplierDetail{SupplierView: *view}
	if out.Documents, err = s.Documents.Documents(ctx, inventory.DocumentFilter{Supplier: id}); err != nil {
		return nil, err
	}
	out.Payments, err = s.Payments(ctx, id)
	return out, err
}

func (s *Service) Pay(ctx context.Context, supplierID string, in PaymentInput) error {
	payment, err := domain.NewPayment(supplierID, in.Amount, in.Method, in.Note)
	if err != nil {
		return err
	}
	return s.Tx(ctx, func(ctx context.Context) error {
		found, err := s.Exists(ctx, supplierID)
		if err != nil {
			return err
		}
		if !found {
			return kernel.NotFound("")
		}
		return s.SavePayment(ctx, payment)
	})
}

func (s *Service) CancelPayment(ctx context.Context, supplierID, id string) error {
	return s.Tx(ctx, func(ctx context.Context) error {
		p, err := s.Payment(ctx, supplierID, id)
		if err != nil {
			return err
		}
		if p == nil {
			return kernel.NotFound("")
		}
		if err := p.Cancel(); err != nil {
			return err
		}
		return s.SavePayment(ctx, *p)
	})
}
