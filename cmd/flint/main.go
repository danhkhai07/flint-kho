// Command flint is the server for one client. It needs a configuration file and a place for its database.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"syscall"
	"time"

	"flintsoftware.vn/flint-kho/internal/access/signin"
	"flintsoftware.vn/flint-kho/internal/platform/backup"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/database"
	"flintsoftware.vn/flint-kho/internal/platform/password"
	"flintsoftware.vn/flint-kho/internal/platform/session"
	"flintsoftware.vn/flint-kho/internal/platform/web"
	"flintsoftware.vn/flint-kho/internal/suite"
	app "flintsoftware.vn/flint-kho/web"
)

const usage = `flint                         mở máy chủ
flint password <mật khẩu>     Kho: tạo giá trị cho FLINT_PASSWORD_VERIFIER
flint password <tên>          sản phẩm có tài khoản: đặt lại mật khẩu của một người
flint backup                  sao lưu ngay
flint restore <file>          khôi phục từ một bản sao lưu, máy chủ phải đang dừng
flint new <thư mục> --name "Tên cửa hàng" [--color "#0f766e"] [--menu top]
                              thư mục cấu hình cho khách mới, dựa trên cấu hình đang dùng`

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		args = []string{"serve"}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	run, ok := map[string]func(context.Context, []string) error{"serve": serve, "password": setPassword, "backup": makeBackup, "restore": restore, "new": newClient}[args[0]]
	if !ok {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err := run(ctx, args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "flint:", err)
		os.Exit(1)
	}
}

func databasePath() string { return cmp.Or(os.Getenv("FLINT_DB"), "flint.sqlite") }
func address() string {
	return net.JoinHostPort(cmp.Or(os.Getenv("HOST"), "127.0.0.1"), cmp.Or(os.Getenv("PORT"), "5240"))
}

// client is the configuration of one client as it lies on the disk.
type client struct {
	folder     string
	cfg        *config.Config
	file, seed []byte
}

func readClient() (*client, error) {
	path := cmp.Or(os.Getenv("FLINT_CONFIG"), "configs/kho/config.json")
	c := &client{folder: filepath.Dir(path)}
	var err error
	if c.file, err = os.ReadFile(path); err != nil {
		return nil, err
	}
	if c.cfg, err = config.Parse(c.file); err != nil {
		return nil, err
	}
	if os.Getenv("FLINT_DEMO") == "0" {
		c.cfg.Demo.Enabled = false
	}
	if c.cfg.Demo.Enabled {
		if c.seed, err = os.ReadFile(filepath.Join(c.folder, c.cfg.Demo.Seed)); err != nil {
			return nil, fmt.Errorf("sample data: %w", err)
		}
	}
	return c, nil
}

// open brings the program up without the web server.
func (c *client) open(ctx context.Context) (*suite.Suite, *backup.Service, error) {
	db, err := database.Open(databasePath())
	if err != nil {
		return nil, nil, err
	}
	s, err := suite.New(ctx, db, c.cfg, c.file, c.seed)
	if err != nil {
		db.Close()
		return nil, nil, err
	}
	copies := &backup.Service{DB: db, Dir: cmp.Or(os.Getenv("FLINT_BACKUPS"), filepath.Join(filepath.Dir(databasePath()), "backups")), Keep: 14}
	if keep, err := strconv.Atoi(os.Getenv("FLINT_BACKUP_KEEP")); err == nil && keep > 0 {
		copies.Keep = keep
	}
	if copies.Dir == "off" {
		copies.Dir = ""
	}
	return s, copies, nil
}

var isBase = regexp.MustCompile(`^((/[\w.-]+)+)?$`)

func serve(ctx context.Context, _ []string) error {
	c, err := readClient()
	if err != nil {
		return err
	}
	s, copies, err := c.open(ctx)
	if err != nil {
		return err
	}
	defer s.DB.Close()

	// Files next to the configuration, such as the client's logo, win over the built-in ones.
	handler := &web.Server{Config: s.Config, Answer: s.Answer, Files: []fs.FS{os.DirFS(filepath.Join(c.folder, "public")), app.Dist()},
		Base: os.Getenv("FLINT_BASE"), TrustProxy: os.Getenv("FLINT_TRUST_PROXY") == "1", FrameAncestors: os.Getenv("FLINT_FRAME_ANCESTORS"),
		Ready: func(ctx context.Context) error { _, err := database.One[int](ctx, s.DB, "SELECT 1"); return err }}
	if !isBase.MatchString(handler.Base) {
		return errors.New("FLINT_BASE phải có dạng /ban-hang")
	}
	setup := ""
	if s.Access == nil {
		if handler.Gate, err = web.NewSharedPassword(session.Store{DB: s.DB}, os.Getenv("FLINT_PASSWORD_VERIFIER")); err != nil {
			return err
		}
	} else {
		gate := &signin.Accounts{Service: s.Access, Sessions: session.Store{DB: s.DB}, Backups: copies}
		if secret := os.Getenv("FLINT_HOST_SECRET"); secret != "" {
			gate.Host = &signin.Host{Secret: secret}
		}
		if url := os.Getenv("FLINT_WEBHOOK_URL"); url != "" {
			s.Guard.Notify = (&signin.Webhook{URL: url, Secret: os.Getenv("FLINT_WEBHOOK_SECRET")}).Run(ctx)
		}
		needed, err := s.Access.NeedsSetup(ctx)
		if err != nil {
			return err
		}
		setup = gate.Prepare(needed && gate.Host == nil)
		handler.Gate = gate
	}
	if !c.cfg.Demo.Enabled {
		go copies.Daily(ctx)
	}

	server := &http.Server{Addr: address(), Handler: handler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 2 * time.Minute}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}
	slog.Info("listening", "address", "http://"+listener.Addr().String()+handler.Base+"/", "name", s.Config.Get().Brand.Name, "modules", c.cfg.Modules, "demo", c.cfg.Demo.Enabled)
	if setup != "" {
		fmt.Println("Lần đầu chạy. Mở trang trên và nhập mã thiết lập:", setup)
	}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done(): // let running requests finish
		closing, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return server.Shutdown(closing)
	}
}

func setPassword(ctx context.Context, args []string) error {
	if len(args) != 1 || args[0] == "" {
		return errors.New(usage)
	}
	c, err := readClient()
	if err != nil {
		return err
	}
	if !c.cfg.WithAccounts() {
		verifier, err := password.Hash(args[0])
		fmt.Println("FLINT_PASSWORD_VERIFIER=" + verifier)
		return err
	}
	s, _, err := c.openExisting(ctx)
	if err != nil {
		return err
	}
	defer s.DB.Close()
	name, fresh, err := s.Access.ResetPassword(ctx, args[0])
	if err != nil {
		return err
	}
	fmt.Printf("Mật khẩu mới của %s: %s\nĐăng nhập rồi đổi lại ngay.\n", name, fresh)
	return nil
}

func (c *client) openExisting(ctx context.Context) (*suite.Suite, *backup.Service, error) {
	if _, err := os.Stat(databasePath()); err != nil {
		return nil, nil, fmt.Errorf("không thấy %s", databasePath())
	}
	return c.open(ctx)
}

func makeBackup(ctx context.Context, _ []string) error {
	c, err := readClient()
	if err != nil {
		return err
	}
	s, copies, err := c.openExisting(ctx)
	if err != nil {
		return err
	}
	defer s.DB.Close()
	name, err := copies.Make(ctx)
	if err == nil {
		fmt.Println("Đã sao lưu:", filepath.Join(copies.Dir, name))
	}
	return err
}

func restore(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New(usage)
	}
	if connection, err := net.DialTimeout("tcp", address(), 2*time.Second); err == nil {
		connection.Close()
		return fmt.Errorf("có chương trình đang chạy ở %s, dừng máy chủ trước khi khôi phục", address())
	}
	aside, err := backup.Restore(ctx, args[0], databasePath())
	if err != nil {
		return fmt.Errorf("chưa khôi phục được: %w", err)
	}
	fmt.Println("Đã khôi phục từ", args[0])
	if aside != "" {
		fmt.Println("Dữ liệu cũ còn ở", aside)
	}
	return nil
}
