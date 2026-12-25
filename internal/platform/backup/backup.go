// Package backup keeps dated archives of a shop: the database with everything in it (pictures too) and the client's own
// configuration and logo. restore.go puts one back.
package backup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/database"
)

type Copy struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	At   string `json:"at"`
}

type Service struct {
	DB      *database.DB
	Dir     string // empty switches backups off
	Keep    int    // how many daily ones stay
	Product string // the module, so that a copy is never put back into another one
	Client  string // the name of the shop, for people who look at an archive
	Version string // of the program
	Folder  string // the client's folder with config.json and public; may be empty
	Hook    string // a program that is given the path of every new archive, to take it to another machine
}

const (
	ending = ".tar.gz"
	safety = "-truoc-khoi-phuc" // made right before a restore
	spare  = 5                  // how many of those stay
)

// Copies made by the first releases are bare databases, and those of JavaScript start with the name of their module.
var name = regexp.MustCompile(`^[a-z]+(-[a-z]+)*-\d[\d-]+(-truoc-khoi-phuc)?\.(sqlite|tar\.gz)$`)

// List returns the copies, newest first.
func (s *Service) List() ([]Copy, error) {
	out := []Copy{}
	if s.Dir == "" {
		return out, nil
	}
	files, err := os.ReadDir(s.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	for _, f := range files {
		if info, err := f.Info(); err == nil && info.Mode().IsRegular() && name.MatchString(f.Name()) {
			out = append(out, Copy{f.Name(), info.Size(), kernel.Stamp(info.ModTime())})
		}
	}
	slices.SortFunc(out, func(a, b Copy) int { return strings.Compare(b.At+b.Name, a.At+a.Name) })
	return out, err
}

// Path is the file of a copy in the list, or empty.
func (s *Service) Path(wanted string) string {
	list, _ := s.List()
	if slices.ContainsFunc(list, func(c Copy) bool { return c.Name == wanted }) {
		return filepath.Join(s.Dir, wanted)
	}
	return ""
}

// Make writes an archive while the shop goes on working, reads it back, and only then removes the oldest ones.
func (s *Service) Make(ctx context.Context) (string, error) { return s.make(ctx, "") }

// Deliver hands an archive to the hook. Without a hook there is nothing to do.
func (s *Service) Deliver(ctx context.Context, file string) error {
	if s.Hook == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Hour)
	defer cancel()
	out, err := exec.CommandContext(ctx, s.Hook, filepath.Join(s.Dir, file)).CombinedOutput()
	if err != nil {
		return fmt.Errorf("đã sao lưu nhưng chưa chép được ra nơi khác: %w: %s", err, kernel.Clip(string(out), 500))
	}
	return nil
}

func (s *Service) make(ctx context.Context, mark string) (string, error) {
	if s.Dir == "" {
		return "", kernel.Invalid("Sao lưu đang tắt.")
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return "", err
	}
	s.sweep()
	work, err := os.MkdirTemp(s.Dir, working)
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	copied := filepath.Join(work, dataFile)
	if _, err := s.DB.Exec(ctx, "VACUUM INTO ?", copied); err != nil {
		return "", err
	}
	if err := forgetSessions(ctx, copied); err != nil {
		return "", err
	}
	if err := Check(ctx, copied); err != nil {
		return "", err
	}
	part := filepath.Join(work, "archive")
	if err := s.pack(ctx, copied, part); err != nil {
		return "", err
	}
	if _, err := Inspect(part); err != nil {
		return "", err
	}
	file, err := s.place(part, mark)
	if err != nil {
		return "", err
	}
	return file, s.prune()
}

// place gives the archive its name. Two copies in one second get two names.
func (s *Service) place(part, mark string) (string, error) {
	stamp := "flint-" + strings.ReplaceAll(s.Product, "_", "-") + "-" + time.Now().UTC().Format("2006-01-02-15-04-05")
	for n := 1; ; n++ {
		file := stamp + mark + ending
		if n > 1 {
			file = fmt.Sprintf("%s-%d%s%s", stamp, n, mark, ending)
		}
		err := os.Link(part, filepath.Join(s.Dir, file)) // refuses a name that is taken, which a rename would not
		if errors.Is(err, os.ErrExist) && n < 100 {
			continue
		}
		if err != nil {
			return "", err
		}
		return file, syncFolder(s.Dir)
	}
}

func (s *Service) prune() error {
	list, err := s.List()
	left := map[bool]int{false: max(1, s.Keep), true: spare}
	for _, c := range list {
		special := strings.Contains(c.Name, safety)
		if left[special]--; left[special] < 0 {
			err = errors.Join(err, os.Remove(filepath.Join(s.Dir, c.Name)))
		}
	}
	return err
}

const working = ".dang-lam-"

// sweep removes what a power cut left behind.
func (s *Service) sweep() {
	files, _ := os.ReadDir(s.Dir)
	for _, f := range files {
		if info, err := f.Info(); err == nil && strings.HasPrefix(f.Name(), working) && time.Since(info.ModTime()) > 24*time.Hour {
			os.RemoveAll(filepath.Join(s.Dir, f.Name()))
		}
	}
}

// forgetSessions takes the sign-ins out of a copy, so that putting it back lets nobody in who has been locked out since.
func forgetSessions(ctx context.Context, path string) error {
	db, err := database.OpenPlain(path)
	if err != nil {
		return err
	}
	defer db.Close()
	found, err := database.Exists(ctx, db, "SELECT 1 FROM sqlite_master WHERE name='sessions'")
	if err != nil || !found {
		return err
	}
	_, err = db.Exec(ctx, "DELETE FROM sessions")
	return err
}

// Check opens a file and reports whether it is a whole database of ours.
func Check(ctx context.Context, path string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	db, err := database.OpenCopy(path)
	if err != nil {
		return err
	}
	defer db.Close()
	state, err := database.One[string](ctx, db, "PRAGMA integrity_check")
	if err != nil {
		return fmt.Errorf("dữ liệu trong bản sao bị hỏng: %w", err)
	}
	if *state != "ok" {
		return fmt.Errorf("dữ liệu trong bản sao bị hỏng: %s", *state)
	}
	ours, err := database.Exists(ctx, db, "SELECT 1 FROM sqlite_master WHERE name='documents'")
	if err == nil && !ours {
		err = errors.New("file này không phải dữ liệu của Flint")
	}
	return err
}

// Daily makes a copy whenever the last one is a day old, until ctx ends.
func (s *Service) Daily(ctx context.Context) {
	if s.Dir == "" {
		return
	}
	for wait := time.After(5 * time.Second); ; wait = time.After(time.Hour) {
		select {
		case <-ctx.Done():
			return
		case <-wait:
		}
		list, err := s.List()
		if err == nil && (len(list) == 0 || list[0].At < kernel.Stamp(time.Now().Add(-23*time.Hour))) {
			var file string
			if file, err = s.Make(ctx); err == nil {
				err = s.Deliver(ctx, file)
			}
		}
		if err != nil {
			slog.Error("backup failed", "error", err)
		}
	}
}
