package domain

import "flintsoftware.vn/flint-kho/internal/kernel"

type Warehouse struct {
	ID, Code, Name, Address string
	Active                  bool
}

// CanClose refuses to close a warehouse that still holds goods.
func (w Warehouse) CanClose(holdsStock bool) error {
	if holdsStock {
		return kernel.Invalid("Kho còn tồn, chuyển hết hàng trước khi ngừng sử dụng.")
	}
	return nil
}

type Item struct {
	ID, Code, Name, Unit string
	CategoryID           *string
	Barcode              string
	Cost, Price          int64 // the cost is typed once, for a new item; after that receipts set it
	MinStock             float64
	Fields               map[string]string // the client's own fields, see itemFields in the configuration
	Note                 string
	Active               bool
	CreatedAt            string
}

func (i Item) CanRetire(wasActive, holdsStock bool) error {
	if wasActive && holdsStock {
		return kernel.Invalid("%s còn tồn kho, xuất hết trước khi ngừng sử dụng.", i.Code)
	}
	return nil
}
