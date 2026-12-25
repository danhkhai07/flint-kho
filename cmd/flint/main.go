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
	"flintsoftware.vn/flint-kho/internal/platform/session"
	"flintsoftware.vn/flint-kho/internal/platform/web"
	"flintsoftware.vn/flint-kho/internal/suite"
	app "flintsoftware.vn/flint-kho/web"
)

const usage = `flint                         mở máy chủ
flint password <mật khẩu>     Kho không có tài khoản: tạo giá trị cho FLINT_PASSWORD_VERIFIER
flint password <tên>          sản phẩm có tài khoản: đặt lại mật khẩu của một người, bỏ trống tên để xem danh sách
flint code                    mã thiết lập để tạo tài khoản chủ lần đầu
flint backup                  sao lưu ngay, máy chủ vẫn chạy
flint backups                 các bản sao lưu đang có
flint verify <file>           kiểm tra một bản sao lưu
flint restore [--config] <file>
                              khôi phục từ một bản sao lưu, máy chủ phải đang dừng; --config lấy cả cấu hình và logo
flint sample <file>           nạp dữ liệu mẫu vào một cửa hàng còn trống, máy chủ phải đang dừng
flint check                   kiểm tra file cấu hình
flint health [số giây]        máy chủ có chạy tốt không, chờ tối đa bấy nhiêu giây
flint version                 phiên bản
flint new <thư mục> --name "Tên cửa hàng" [--color "#0f766e"] [--menu top] [--keep]
                              thư mục cấu hình cho khách mới, dựa trên cấu hình đang dùng; --keep chép nguyên
                              cấu hình đó, cả logo và biểu tượng`

var commands = map[string]func(context.Context, []string) error{"serve": serve, "password": setPassword, "code": showCode, "backup": makeBackup, "backups": listBackups,
	"verify": verify, "restore": restore, "sample": loadSample, "check": check, "health": health, "version": version, "new": newClient}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		args = []string{"serve"}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	run, ok := commands[args[0]]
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
func port() string         { return cmp.Or(os.Getenv("PORT"), "5240") }
func address() string      { return net.JoinHostPort(cmp.Or(os.Getenv("HOST"), "127.0.0.1"), port()) }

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

// product is the module that gives the program its pages.
func (c *client) product() string {
	if len(c.cfg.Modules) == 0 {
		return "kho"
	}
	return c.cfg.Modules[0]
}

// open brings the program up without the web server.
func (c *client) open(ctx context.Context) (*suite.Suite, error) {
	db, err := database.Open(databasePath())
	if err != nil {
		return nil, err
	}
	s, err := suite.New(ctx, db, c.cfg, c.file, c.seed)
	if err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// copies are the backups of this client.
func (c *client) copies(db *database.DB) *backup.Service {
	s := &backup.Service{DB: db, Dir: cmp.Or(os.Getenv("FLINT_BACKUPS"), filepath.Join(filepath.Dir(databasePath()), "backups")), Keep: 14,
		Product: c.product(), Client: c.cfg.Brand.Name, Version: config.Version, Folder: c.folder, Hook: os.Getenv("FLINT_BACKUP_HOOK")}
	if keep, err := strconv.Atoi(os.Getenv("FLINT_BACKUP_KEEP")); err == nil && keep > 0 {
		s.Keep = keep
	}
	if s.Dir == "off" {
		s.Dir = ""
	}
	return s
}

var isBase = regexp.MustCompile(`^((/[\w.-]+)+)?$`)
var isCookie = regexp.MustCompile(`^[\w-]*$`)

func serve(ctx context.Context, _ []string) error {
	c, err := readClient()
	if err != nil {
		return err
	}
	release, err := occupy(databasePath())
	if err != nil {
		return err
	}
	defer release()
	s, err := c.open(ctx)
	if err != nil {
		return err
	}
	defer s.DB.Close()
	copies := c.copies(s.DB)

	// Files next to the configuration, such as the client's logo, win over the built-in ones.
	handler := &web.Server{Config: s.Config, Answer: s.Answer, Files: []fs.FS{os.DirFS(filepath.Join(c.folder, "public")), app.Dist()},
		Base: os.Getenv("FLINT_BASE"), Cookie: os.Getenv("FLINT_COOKIE"), TrustProxy: os.Getenv("FLINT_TRUST_PROXY") == "1", FrameAncestors: os.Getenv("FLINT_FRAME_ANCESTORS"),
		Ready: func(ctx context.Context) error { _, err := database.One[int](ctx, s.DB, "SELECT 1"); return err }}
	if !isBase.MatchString(handler.Base) {
		return errors.New("FLINT_BASE phải có dạng /ban-hang")
	}
	if !isCookie.MatchString(handler.Cookie) {
		return errors.New("FLINT_COOKIE chỉ gồm chữ không dấu, số, _ và -")
	}
	setup := ""
	if s.Access == nil {
		if handler.Gate, err = web.NewSharedPassword(session.Store{DB: s.DB}, os.Getenv("FLINT_PASSWORD_VERIFIER")); err != nil {
			return err
		}
	} else {
		gate := &signin.Accounts{Service: s.Access, Sessions: session.Store{DB: s.DB}, Backups: copies, Opened: func() { os.Remove(codeFile()) }}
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
		if setup = gate.Prepare(needed && gate.Host == nil && !c.cfg.Demo.Enabled); setup != "" {
			err = os.WriteFile(codeFile(), []byte(setup+"\n"), 0o600)
		} else if err = os.Remove(codeFile()); errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		if err != nil {
			return err
		}
		handler.Gate = gate
	}
	if !c.cfg.Demo.Enabled && os.Getenv("FLINT_BACKUP_DAILY") != "0" {
		go copies.Daily(ctx)
	}

	server := &http.Server{Addr: address(), Handler: handler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 2 * time.Minute}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}
	slog.Info("listening", "address", "http://"+listener.Addr().String()+handler.Base+"/", "name", s.Config.Get().Brand.Name, "modules", c.cfg.Modules, "demo", c.cfg.Demo.Enabled, "version", config.Version)
	if setup != "" {
		fmt.Println("Lần đầu chạy. Mở trang trên và nhập mã thiết lập:", setup)
	}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	go watchdog(ctx, handler.Ready)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done(): // let running requests finish
		closing, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return server.Shutdown(closing)
	}
}
