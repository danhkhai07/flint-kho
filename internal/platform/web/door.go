package web

import (
	"context"
	"io"
	"net/http"
	"sync"
	"time"

	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/router"
)

// Door is an address that other sites may post to without signing in. It takes few tries, small bodies and nothing else.
type Door struct {
	PerMinute int
	MaxBody   int64

	mu     sync.Mutex
	minute int64
	visits map[string]int
}

func (d *Door) tooMany(address string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if now := time.Now().Unix() / 60; now != d.minute {
		d.minute, d.visits = now, map[string]int{}
	}
	d.visits[address]++
	return d.visits[address] > d.PerMinute
}

// Answer reads the body into the visit and runs do. headers are the ones that browsers may send along.
func (d *Door) Answer(v *Visit, headers string, do func(ctx context.Context) (router.Response, error)) router.Response {
	h := v.W.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Access-Control-Allow-Headers", headers)
	h.Set("Access-Control-Allow-Methods", "POST")
	switch {
	case v.Method == http.MethodOptions:
		return router.Response{Status: 204, Type: "text/plain", Body: ""}
	case v.Method != http.MethodPost:
		return router.Response{Status: 405, Body: router.ErrorReply{Error: "Chỉ nhận POST."}}
	case d.tooMany(v.Address):
		return router.Failure(v.Request, kernel.Refuse(kernel.KindTooMany, "Gửi quá nhiều, thử lại sau một phút."))
	}
	var err error
	if v.Body, err = io.ReadAll(http.MaxBytesReader(v.W, v.R.Body, d.MaxBody)); err != nil {
		return router.Failure(v.Request, kernel.Refuse(kernel.KindTooLarge, "Nội dung quá lớn."))
	}
	res, err := do(v.R.Context())
	if err != nil {
		return router.Failure(v.Request, err)
	}
	return res
}
