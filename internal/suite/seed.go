package suite

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"time"

	stock "flintsoftware.vn/flint-kho/internal/inventory/app"
	"flintsoftware.vn/flint-kho/internal/inventory/domain"
	"flintsoftware.vn/flint-kho/internal/kernel"
	buying "flintsoftware.vn/flint-kho/internal/purchasing/app"
	supplier "flintsoftware.vn/flint-kho/internal/purchasing/domain"
)

// seedData is seed/demo.json. Things refer to each other by code, and days count back from today.
type seedData struct {
	Warehouses []stock.WarehouseInput `json:"warehouses"`
	Categories []string               `json:"categories"`
	Items      []struct {
		stock.ItemInput
		Image    string     `json:"image"`
		MinStock kernel.Num `json:"minStock"`
	} `json:"items"`
	Suppliers []struct {
		buying.SupplierInput
		TaxCode        string     `json:"taxCode"`
		OpeningPayable kernel.Num `json:"openingPayable"`
	} `json:"suppliers"`
	Documents []struct {
		Type        domain.DocumentType `json:"type"`
		DaysAgo     int                 `json:"daysAgo"`
		Warehouse   string              `json:"warehouse"`
		ToWarehouse string              `json:"toWarehouse"`
		Supplier    string              `json:"supplier"`
		Reason      string              `json:"reason"`
		Note        string              `json:"note"`
		Ref         string              `json:"ref"`
		Paid        kernel.Num          `json:"paid"`
		Draft       bool                `json:"draft"`
		Lines       lines               `json:"lines"` // code, quantity, unit cost
	} `json:"documents"`
	Payments []struct {
		Supplier string `json:"supplier"`
		DaysAgo  int    `json:"daysAgo"`
		Amount   int64  `json:"amount"`
		Method   string `json:"method"`
		Note     string `json:"note"`
	} `json:"payments"`
}

// lines are written as [code, number, price]. The number and the price may be left out.
type lines [][3]json.RawMessage

func (list lines) each(ids map[string]string, do func(item string, qty, price kernel.Num)) error {
	for _, l := range list {
		var code string
		var qty, price kernel.Num
		for i, v := range []any{&code, &qty, &price} {
			if l[i] == nil {
				continue
			}
			if err := json.Unmarshal(l[i], v); err != nil {
				return err
			}
		}
		item, err := ref(ids, code)
		if err != nil {
			return err
		}
		do(item, qty, price)
	}
	return nil
}

// happening is something that took place on a day. A shop with sales is told in the order things happened, because
// goods must have come in before they can be sold.
type happening struct {
	daysAgo, rank int
	do            func() error
}

func (data *seedData) load(ctx context.Context, s *Suite) error {
	ids := map[string]string{}
	var err error
	keep := func(code string, save func() (string, error)) {
		if err == nil {
			ids[code], err = save()
		}
	}
	for _, w := range data.Warehouses {
		keep(w.Code, func() (string, error) { return s.Inventory.SaveWarehouse(ctx, "", w) })
	}
	for _, c := range data.Categories {
		keep("category "+c, func() (string, error) { return s.Inventory.CategoryID(ctx, c) })
	}
	for _, i := range data.Items {
		i.ItemInput.MinStock = i.MinStock
		keep(i.Code, func() (string, error) { return s.Inventory.SaveItem(ctx, "", i.ItemInput) })
	}
	for _, x := range data.Suppliers {
		x.SupplierInput.TaxCode, x.SupplierInput.OpeningPayable = x.TaxCode, x.OpeningPayable
		keep(x.Code, func() (string, error) { return s.Purchasing.SaveSupplier(ctx, "", x.SupplierInput) })
	}
	if err != nil {
		return err
	}
	zone := time.FixedZone("shop", s.Config.Get().UTCOffsetMinutes*60)
	at := func(ago int) string { // some time in the working day
		now := time.Now().In(zone)
		t := now.AddDate(0, 0, -ago)
		t = time.Date(t.Year(), t.Month(), t.Day(), 9+ago%7, ago*13%60, 0, 0, zone)
		if t.After(now) {
			t = now
		}
		return kernel.Stamp(t)
	}
	paidAt := at
	events := []happening{}
	for n, d := range data.Documents {
		events = append(events, happening{d.DaysAgo, 0, func() (err error) {
			in := stock.DocumentInput{Type: d.Type, Reason: d.Reason, Note: d.Note, Ref: d.Ref, Paid: d.Paid, OccurredAt: at(d.DaysAgo), Complete: !d.Draft}
			for target, code := range map[*string]string{&in.WarehouseID: cmp.Or(d.Warehouse, data.Warehouses[0].Code), &in.ToWarehouseID: d.ToWarehouse, &in.SupplierID: d.Supplier} {
				if *target, err = ref(ids, code); err != nil {
					return err
				}
			}
			err = d.Lines.each(ids, func(item string, qty, cost kernel.Num) {
				in.Lines = append(in.Lines, stock.LineInput{ItemID: item, Qty: qty, UnitCost: cost, ActualQty: qty})
			})
			if err == nil {
				_, err = s.Inventory.SaveDocument(ctx, "", in)
			}
			if err != nil {
				return fmt.Errorf("sample document %d: %w", n+1, err)
			}
			return nil
		}})
	}
	for _, e := range events {
		if err := e.do(); err != nil {
			return err
		}
	}
	for _, p := range data.Payments {
		id, err := ref(ids, p.Supplier)
		if err != nil {
			return err
		}
		if err := s.Purchasing.SavePayment(ctx, supplier.Payment{ID: kernel.NewID(), SupplierID: id, Amount: p.Amount, Method: p.Method, Note: p.Note, OccurredAt: paidAt(p.DaysAgo)}); err != nil {
			return err
		}
	}
	return nil
}
