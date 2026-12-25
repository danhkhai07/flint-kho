package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"flintsoftware.vn/flint-kho/internal/platform/backup"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/database"
	"flintsoftware.vn/flint-kho/internal/platform/password"
	"flintsoftware.vn/flint-kho/internal/suite"
)

// The commands for whoever looks after the server.

func codeFile() string { return databasePath() + ".ma-thiet-lap" }

func showCode(context.Context, []string) error {
	code, err := os.ReadFile(codeFile())
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("không có mã: đã có tài khoản chủ, hoặc máy chủ chưa chạy lần nào")
	}
	fmt.Print(string(code))
	return err
}

func version(context.Context, []string) error { fmt.Println(config.Version); return nil }

func check(context.Context, []string) error {
	c, err := readClient()
	if err == nil {
		fmt.Printf("Cấu hình dùng được: %s, module %s\n", c.cfg.Brand.Name, strings.Join(c.cfg.Modules, ", "))
	}
	return err
}

func health(ctx context.Context, args []string) error {
	wait := 0
	if len(args) > 0 {
		var err error
		if wait, err = strconv.Atoi(args[0]); err != nil {
			return errors.New(usage)
		}
	}
	host := cmp.Or(os.Getenv("HOST"), "127.0.0.1")
	if host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	url := "http://" + host + ":" + port() + os.Getenv("FLINT_BASE") + "/healthz"
	client := &http.Client{Timeout: 5 * time.Second}
	for end := time.Now().Add(time.Duration(wait) * time.Second); ; {
		res, err := client.Get(url)
		if err == nil {
			body, _ := io.ReadAll(io.LimitReader(res.Body, 100))
			res.Body.Close()
			if res.StatusCode == http.StatusOK && string(body) == "ok" {
				fmt.Println("ok")
				return nil
			}
			err = fmt.Errorf("%s trả lời %s", url, res.Status)
		}
		if time.Now().After(end) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func setPassword(ctx context.Context, args []string) error {
	c, err := readClient()
	if err != nil {
		return err
	}
	if !c.cfg.WithAccounts() {
		if len(args) != 1 || args[0] == "" {
			return errors.New(usage)
		}
		verifier, err := password.Hash(args[0])
		fmt.Println("FLINT_PASSWORD_VERIFIER=" + verifier)
		return err
	}
	if err := exists(databasePath()); err != nil {
		return err
	}
	s, err := c.open(ctx)
	if err != nil {
		return err
	}
	defer s.DB.Close()
	if len(args) == 0 {
		list, err := s.Access.Users(ctx)
		if err != nil {
			return err
		}
		for _, u := range list.Users {
			state := ""
			if !u.Active {
				state = " (đã khóa)"
			}
			fmt.Printf("%-24s %-10s %s%s\n", u.Username, u.Role, u.Name, state)
		}
		return nil
	}
	name, fresh, err := s.Access.ResetPassword(ctx, args[0])
	if err != nil {
		return err
	}
	fmt.Printf("Mật khẩu mới của %s: %s\nĐăng nhập rồi đổi lại ngay. Các máy đang đăng nhập bằng tài khoản này đã bị đăng xuất.\n", name, fresh)
	return nil
}

func exists(path string) error {
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("không thấy %s", path)
	}
	return nil
}

// makeBackup only reads: it must not bring the tables up to date, because the copy before an upgrade has to fit the
// program of today.
func makeBackup(ctx context.Context, _ []string) error {
	c, err := readClient()
	if err != nil {
		return err
	}
	if err := exists(databasePath()); err != nil {
		return err
	}
	db, err := database.OpenPlain(databasePath())
	if err != nil {
		return err
	}
	defer db.Close()
	copies := c.copies(db)
	name, err := copies.Make(ctx)
	if err != nil {
		return err
	}
	fmt.Println(filepath.Join(copies.Dir, name))
	return copies.Deliver(ctx, name)
}

func listBackups(context.Context, []string) error {
	c, err := readClient()
	if err != nil {
		return err
	}
	copies := c.copies(nil)
	list, err := copies.List()
	for _, b := range list {
		fmt.Printf("%s  %8.1f MB  %s\n", b.At, float64(b.Size)/(1<<20), filepath.Join(copies.Dir, b.Name))
	}
	return err
}

func verify(_ context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New(usage)
	}
	m, err := backup.Inspect(args[0])
	if err == nil {
		fmt.Printf("Bản sao lưu tốt: %s, module %s, phiên bản %s, lúc %s, %d file\n", m.Client, m.Product, m.Version, m.MadeAt, len(m.Files))
	}
	return err
}

func restore(ctx context.Context, args []string) error {
	settings := len(args) > 0 && args[0] == "--config"
	if settings {
		args = args[1:]
	}
	if len(args) != 1 {
		return errors.New(usage)
	}
	c, err := readClient()
	if err != nil {
		return err
	}
	release, err := occupy(databasePath())
	if err != nil {
		return err
	}
	defer release()
	plan := backup.Plan{From: args[0], Path: databasePath(), Product: c.product(), Current: c.copies(nil), Try: c.try}
	if plan.Current.Dir == "" {
		plan.Current.Dir = filepath.Join(filepath.Dir(databasePath()), "backups") // the old data is kept in any case
	}
	if settings {
		plan.Folder = c.folder
	}
	done, err := backup.Restore(ctx, plan)
	if err != nil && done == nil {
		return fmt.Errorf("chưa khôi phục, dữ liệu hiện tại còn nguyên: %w", err)
	}
	if err != nil {
		return err
	}
	fmt.Println("Đã khôi phục từ", args[0])
	if done.Safety != "" {
		fmt.Println("Dữ liệu trước đó nằm trong", filepath.Join(plan.Current.Dir, done.Safety))
	}
	if done.Aside != "" {
		fmt.Println("Dữ liệu trước đó không đọc được nữa, file gốc còn ở", done.Aside)
	}
	if done.Folder != "" {
		fmt.Println("Cấu hình trước đó nằm trong", done.Folder)
	}
	return nil
}

// try opens restored data the way the server will, and refuses data that belongs to other modules.
func (c *client) try(ctx context.Context, path string) error {
	db, err := database.Open(path)
	if err != nil {
		return err
	}
	defer db.Close()
	s, err := suite.New(ctx, db, c.cfg, c.file, nil)
	if err != nil {
		return fmt.Errorf("phiên bản đang cài không mở được dữ liệu này, có thể do phiên bản mới hơn tạo ra: %w", err)
	}
	strange, err := s.Strange(ctx)
	if err == nil && len(strange) > 0 {
		err = fmt.Errorf("bản sao lưu này có dữ liệu của phần chưa bật ở đây: %s", strings.Join(strange, ", "))
	}
	return err
}

// loadSample fills an empty shop with sample data. People still sign in with accounts of their own.
func loadSample(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New(usage)
	}
	c, err := readClient()
	if err != nil {
		return err
	}
	seed, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	release, err := occupy(databasePath())
	if err != nil {
		return err
	}
	defer release()
	db, err := database.Open(databasePath())
	if err != nil {
		return err
	}
	defer db.Close()
	if err := suite.Sample(ctx, db, c.cfg, c.file, seed); err != nil {
		return err
	}
	fmt.Println("Đã nạp dữ liệu mẫu.")
	return nil
}
