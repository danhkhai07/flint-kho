// Package config reads the one file that makes a copy of Flint belong to a client.
package config

import (
	"encoding/json"
	"fmt"
	"slices"
	"sync/atomic"

	"flintsoftware.vn/flint-kho/internal/kernel"
)

type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}
type Brand struct {
	Name    string `json:"name"`
	Tagline string `json:"tagline"`
	Accent  string `json:"accent"`
	Logo    string `json:"logo"`
}
type Labels struct {
	Item      string `json:"item"`
	ItemShort string `json:"itemShort"`
	Warehouse string `json:"warehouse"`
	Supplier  string `json:"supplier"`

	Customer  string `json:"customer"`
	Quote     string `json:"quote"`
	Order     string `json:"order"`
	Invoice   string `json:"invoice"`
	Return    string `json:"return"`
	Shipment  string `json:"shipment"`
	PriceBook string `json:"priceBook"`
	Fee       string `json:"fee"`
	Deal      string `json:"deal"`
	Task      string `json:"task"`
	Job       string `json:"job"`
}
type Currency struct {
	Code     string `json:"code"`
	Symbol   string `json:"symbol"`
	Decimals int    `json:"decimals"`
}
type Config struct {
	Modules            []string          `json:"modules"`
	Accounts           bool              `json:"accounts"` // an account for everyone; the products that sell always have them, Flint Kho when this is on
	Brand              Brand             `json:"brand"`
	Labels             Labels            `json:"labels"`
	Currency           Currency          `json:"currency"`
	QuantityDecimals   kernel.Precision  `json:"quantityDecimals"`
	UTCOffsetMinutes   int               `json:"utcOffsetMinutes"`
	Units              []string          `json:"units"`
	Numbering          map[string]string `json:"numbering"`
	IssueReasons       []Option          `json:"issueReasons"`
	PaymentMethods     []string          `json:"paymentMethods"`
	ItemFields         []Option          `json:"itemFields"`
	AllowNegativeStock bool              `json:"allowNegativeStock"`
	Demo               Demo              `json:"demo"`
	Roles              []Role            `json:"roles"` // the owner comes first and may do everything
	Company            Company           `json:"company"`
	Staff              []string          `json:"-"` // sellers or mechanics without an account
	Carers             []Carer           `json:"-"` // whose account may look after customers
	Selling
	CRM
	Garage
}

// Selling is what the sales module adds.
type Selling struct {
	Layout               string            `json:"layout"` // side or top
	CustomerGroups       []Group           `json:"customerGroups"`
	WalkInCustomer       string            `json:"walkInCustomer"`
	CategoryIcons        map[string]string `json:"categoryIcons"`
	Salespeople          []string          `json:"salespeople"` // with everyone whose account may sell
	Channels             []string          `json:"channels"`
	ReturnReasons        []string          `json:"returnReasons"`
	FailedDeliveryReason string            `json:"failedDeliveryReason"`
	Carriers             []string          `json:"carriers"`
	PriceRounding        float64           `json:"priceRounding"`
	TaxRates             []float64         `json:"taxRates"`
	DefaultTaxRate       float64           `json:"defaultTaxRate"`
	DefaultTermDays      int               `json:"defaultTermDays"`
	QuoteValidDays       int               `json:"quoteValidDays"`
	QuoteTerms           string            `json:"quoteTerms"`
	CreditLimit          string            `json:"creditLimit"` // warn, block or off
	ShowProfit           bool              `json:"showProfit"`
	WarehousePages       bool              `json:"warehousePages"`
	SaleIssueReason      string            `json:"saleIssueReason"`
	TransferMethod       string            `json:"transferMethod"` // the way of paying that shows a QR code
	Transfer             Transfer          `json:"transfer"`
	Shifts               string            `json:"shifts"` // off, optional or required
}

// CRM is what looking after customers adds.
type CRM struct {
	SalesPages  bool       `json:"salesPages"` // orders, deliveries, debts and stock; without them a quote that is agreed on is the sale
	POS         bool       `json:"pos"`        // and the till among them
	Pipeline    []Stage    `json:"pipeline"`   // the steps of a sale
	Sources     []string   `json:"sources"`
	LostReasons []string   `json:"lostReasons"`
	Outcomes    []string   `json:"outcomes"`
	Tags        []string   `json:"tags"`
	SleepDays   float64    `json:"sleepDays"` // without an order for longer than this, a customer has gone quiet
	CarePlans   []CarePlan `json:"carePlans"`
	Templates   []Template `json:"templates"`
	Intake      Intake     `json:"intake"`
}

// Stage is one step. Its id stays for life, so that a step can be renamed.
type Stage struct {
	ID     string  `json:"id"`
	Label  string  `json:"label"`
	Chance float64 `json:"chance"` // of winning, in percent
	Days   float64 `json:"days"`   // a deal that stays longer is stuck; zero is no limit
	Auto   string  `json:"auto"`   // "quote": a deal comes here by itself when its quote is sent
}

// CarePlan is a few follow-ups laid out in advance.
type CarePlan struct {
	ID    string     `json:"id"`
	Label string     `json:"label"`
	When  string     `json:"when"` // manual, new (with a new deal) or won
	Steps []CareStep `json:"steps"`
}
type CareStep struct {
	Days  float64 `json:"days"`
	Kind  string  `json:"kind"`
	Title string  `json:"title"`
}
type Template struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Body  string `json:"body"`
}

// Intake is about new customers that come in by themselves.
type Intake struct {
	Assign      string  `json:"assign"`      // none or rotate
	CallMinutes float64 `json:"callMinutes"` // somebody has to call within this time; zero is no reminder
	Source      string  `json:"source"`      // for those who do not say where they come from
}

// Carer is somebody who can look after customers.
type Carer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}
type Company struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Phone   string `json:"phone"`
	TaxCode string `json:"taxCode"`
	Bank    string `json:"bank"`
}
type Group struct {
	ID       string  `json:"id"`
	Label    string  `json:"label"`
	Discount float64 `json:"discount"`
}
type Transfer struct {
	Bin     string `json:"bin"`
	Account string `json:"account"`
	Name    string `json:"name"`
}

// Role is a set of permissions. MaxDiscount is how far below the price its people may sell, in percent.
type Role struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Can         []string `json:"can"`
	MaxDiscount float64  `json:"maxDiscount"`
}

// Demo says how the sample shop is made. Seeds are files next to the configuration, read in order.
type Demo struct {
	Enabled bool        `json:"enabled"`
	Seed    string      `json:"seed,omitempty"`
	Local   bool        `json:"local,omitempty"` // set by the browser demo: the data stays on the visitor's device
	Users   [][3]string `json:"users,omitempty"` // username, name and role
}

func (c *Config) Clock() kernel.Clock { return kernel.Clock{OffsetMinutes: c.UTCOffsetMinutes} }

// Has reports whether a module is switched on.
func (c *Config) Has(module string) bool { return slices.Contains(c.Modules, module) }

// WithAccounts reports whether everyone signs in with an account of their own.
func (c *Config) WithAccounts() bool {
	return c.Accounts || c.Sells() || c.Has("gara")
}

// Sells reports whether the product has the sales module. The CRM is built on it.
func (c *Config) Sells() bool { return c.Has("banhang") || c.Has("crm") }

func (c *Config) Group(id string) *Group {
	for i := range c.CustomerGroups {
		if c.CustomerGroups[i].ID == id {
			return &c.CustomerGroups[i]
		}
	}
	return nil
}

// Step finds a step of the pipeline.
func (c *Config) Step(id string) *Stage {
	if i := c.StepIndex(id); i >= 0 {
		return &c.Pipeline[i]
	}
	return nil
}
func (c *Config) StepIndex(id string) int {
	return slices.IndexFunc(c.Pipeline, func(s Stage) bool { return s.ID == id })
}

// Live is the configuration in use. Some of it can be changed on screen while the program runs, so ask for it
// each time instead of keeping it.
type Live struct{ now atomic.Pointer[Config] }

func NewLive(c *Config) *Live { l := &Live{}; l.Set(c); return l }
func (l *Live) Get() *Config  { return l.now.Load() }
func (l *Live) Set(c *Config) { l.now.Store(c) }

// Modules that can be switched on in "modules".
var known = []string{"kho"}

// Parse reads the file and fills in what a client did not set. A value that cannot work stops the start-up.
func Parse(raw []byte) (*Config, error) {
	c := &Config{
		Modules:          []string{"kho"},
		Brand:            Brand{Name: "Flint", Accent: "#0b63ce", Logo: "/flint.svg"},
		Labels:           Labels{"Hàng hóa", "hàng", "Kho", "Nhà cung cấp", "Khách hàng", "Báo giá", "Đơn hàng", "Hóa đơn", "Trả hàng", "Giao hàng", "Bảng giá", "Phí giao hàng", "Cơ hội", "Việc hẹn", "Phiếu sửa chữa"},
		Currency:         Currency{"VND", "₫", 0},
		UTCOffsetMinutes: 420,
		Units:            []string{"Cái"},
		Numbering: map[string]string{"receipt": "PN", "issue": "PX", "transfer": "CK", "count": "KK", "supplier_return": "TH", "item": "HH", "supplier": "NCC", "warehouse": "K",
			"quote": "BG", "order": "DH", "collect": "PT", "refund": "PC", "return": "TR", "shipment": "VD", "customer": "KH", "shift": "CA", "deal": "CH", "job": "SC", "job_return": "TK", "service": "DV"},
		IssueReasons:   []Option{{"sale", "Xuất bán"}, {"other", "Khác"}},
		PaymentMethods: []string{"Tiền mặt", "Chuyển khoản"},
		Selling: Selling{Layout: "side", WalkInCustomer: "KHACHLE", CustomerGroups: []Group{{"retail", "Khách lẻ", 0}}, FailedDeliveryReason: "Giao không thành công", PriceRounding: 1, TaxRates: []float64{0},
			QuoteValidDays: 7, CreditLimit: "warn", ShowProfit: true, WarehousePages: true, SaleIssueReason: "sale", TransferMethod: "Chuyển khoản", Shifts: "optional"},
		CRM: CRM{SleepDays: 60, Intake: Intake{Assign: "none", CallMinutes: 15}, Sources: []string{"Facebook", "Zalo", "Website", "Giới thiệu", "Khách cũ"},
			LostReasons: []string{"Giá cao", "Chọn bên khác", "Chưa có nhu cầu", "Không liên lạc được"}, Outcomes: []string{"Nghe máy", "Không nghe máy", "Hẹn gọi lại", "Quan tâm", "Không quan tâm"},
			Pipeline: []Stage{{"new", "Mới", 10, 2, ""}, {"talk", "Đang trao đổi", 30, 7, ""}, {"quote", "Đã báo giá", 50, 7, "quote"}, {"deal", "Đang chốt", 80, 7, ""}}},
		Garage: Garage{RepairIssueReason: "repair", RemindDays: 14, OpenFrom: 8, OpenTo: 18, Booking: Booking{Days: 14, Notice: 2}, VehicleTypes: []VehicleType{{"car", "Ô tô", 5000, 6}, {"bike", "Xe máy", 3000, 3}}},
	}
	if err := json.Unmarshal(raw, c); err != nil {
		return nil, fmt.Errorf("configuration: %w", err)
	}
	// The CRM alone has customers, deals and quotes. Orders, deliveries and debts come with the sales module.
	var said struct {
		SalesPages *bool `json:"salesPages"`
	}
	if json.Unmarshal(raw, &said) == nil && said.SalesPages == nil {
		c.SalesPages = !c.Has("crm") || c.Has("banhang")
	}
	for _, m := range c.Modules {
		if !slices.Contains(known, m) {
			return nil, fmt.Errorf("configuration: unknown module %q, choose from %v", m, known)
		}
	}
	if c.Has("gara") && c.Sells() {
		return nil, fmt.Errorf("configuration: gara keeps its own customers and cannot run together with banhang or crm")
	}
	if c.Has("gara") && len(c.VehicleTypes) == 0 {
		return nil, fmt.Errorf("configuration: vehicleTypes needs at least one entry")
	}
	if c.QuantityDecimals < 0 || c.QuantityDecimals > 4 {
		return nil, fmt.Errorf("configuration: quantityDecimals must be 0 to 4")
	}
	for name, list := range map[string]int{"units": len(c.Units), "issueReasons": len(c.IssueReasons), "paymentMethods": len(c.PaymentMethods)} {
		if list == 0 {
			return nil, fmt.Errorf("configuration: %s needs at least one entry", name)
		}
	}
	if len(c.TaxRates) == 0 || len(c.CustomerGroups) == 0 {
		return nil, fmt.Errorf("configuration: taxRates and customerGroups need at least one entry")
	}
	if len(c.Pipeline) < 2 {
		return nil, fmt.Errorf("configuration: pipeline needs at least two steps")
	}
	// The web app gets an empty list, never null.
	if c.ItemFields == nil {
		c.ItemFields = []Option{}
	}
	for _, list := range []*[]string{&c.Salespeople, &c.Staff, &c.Channels, &c.ReturnReasons, &c.Carriers, &c.Sources, &c.LostReasons, &c.Outcomes, &c.Tags, &c.Bays, &c.Technicians, &c.Advisers, &c.Origins} {
		if *list == nil {
			*list = []string{}
		}
	}
	if c.Booking.Closed == nil {
		c.Booking.Closed = []int{}
	}
	if c.CarePlans == nil {
		c.CarePlans = []CarePlan{}
	}
	if c.Templates == nil {
		c.Templates = []Template{}
	}
	if c.Makes == nil {
		c.Makes = Makes{}
	}
	if c.CategoryIcons == nil {
		c.CategoryIcons = map[string]string{}
	}
	return c, nil
}
