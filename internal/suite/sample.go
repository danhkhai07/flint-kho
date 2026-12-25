package suite

import (
	"context"
	"errors"

	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/database"
)

// Sample fills an empty shop with sample data once. Unlike the demo it stays an ordinary shop: people need an account
// to get in, and nothing can be loaded again from the screen.
func Sample(ctx context.Context, db *database.DB, cfg *config.Config, file, seed []byte) error {
	s, err := New(ctx, db, cfg, file, nil)
	if err != nil {
		return err
	}
	checks := []string{"SELECT 1 FROM items", "SELECT 1 FROM documents"}
	if s.Access != nil {
		checks = append(checks, "SELECT 1 FROM users")
	}
	for _, query := range checks {
		used, err := database.Exists(ctx, db, query)
		if err != nil {
			return err
		}
		if used {
			return errors.New("đã có dữ liệu, chỉ nạp mẫu vào cửa hàng còn trống")
		}
	}
	return db.Tx(ctx, func(ctx context.Context) error {
		if s, err = New(ctx, db, cfg, file, seed); err != nil {
			return err
		}
		if err := s.LoadDemo(ctx); err != nil || s.Access == nil {
			return err
		}
		return s.Access.KeepDemoPeople(ctx)
	})
}
