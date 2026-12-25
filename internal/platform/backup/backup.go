// Package backup keeps dated copies of the database next to it, and puts one back.
package backup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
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
	DB   *database.DB
	Dir  string // empty switches backups off
	Keep int
}

// Copies made by the JavaScript releases start with the name of their module.
var name = regexp.MustCompile(`^[a-z]+-[\d-]+\.sqlite$`)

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
		if info, err := f.Info(); err == nil && name.MatchString(f.Name()) {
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

// Make writes a copy, checks that it can be read and only then removes the oldest ones.
func (s *Service) Make(ctx context.Context) (string, error) {
	if s.Dir == "" {
		return "", kernel.Invalid("Sao lưu đang tắt.")
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return "", err
	}
	file := "flint-" + time.Now().UTC().Format("2006-01-02-15-04-05") + ".sqlite"
	part := filepath.Join(s.Dir, file+".part")
	os.Remove(part)
	defer os.Remove(part)
	if _, err := s.DB.Exec(ctx, "VACUUM INTO ?", part); err != nil {
		return "", err
	}
	if err := os.Chmod(part, 0o600); err != nil {
		return "", err
	}
	if err := Check(ctx, part); err != nil {
		return "", err
	}
	if err := os.Rename(part, filepath.Join(s.Dir, file)); err != nil {
		return "", err
	}
	list, err := s.List()
	for _, old := range list[min(max(1, s.Keep), len(list)):] {
		os.Remove(filepath.Join(s.Dir, old.Name))
	}
	return file, err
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
		return err
	}
	if *state != "ok" {
		return fmt.Errorf("the copy is damaged: %s", *state)
	}
	ours, err := database.Exists(ctx, db, "SELECT 1 FROM sqlite_master WHERE name='documents'")
	if err == nil && !ours {
		err = errors.New("the file is not a Flint database")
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
			_, err = s.Make(ctx)
		}
		if err != nil {
			slog.Error("backup failed", "error", err)
		}
	}
}

// Restore puts a copy in the place of the database. The old data is kept under another name, which it returns.
// The server must not be running.
func Restore(ctx context.Context, from, path string) (aside string, err error) {
	if err := Check(ctx, from); err != nil {
		return "", err
	}
	raw, err := os.ReadFile(from)
	if err != nil {
		return "", err
	}
	part := path + ".part"
	if err := os.WriteFile(part, raw, 0o600); err != nil {
		return "", err
	}
	if _, err := os.Stat(path); err == nil {
		aside = fmt.Sprintf("%s.truoc-khoi-phuc-%d", path, time.Now().UnixMilli())
		for _, end := range []string{"", "-wal", "-shm"} { // the newest changes may still be in the -wal file
			if err := os.Rename(path+end, aside+end); err != nil && !errors.Is(err, os.ErrNotExist) {
				return aside, err
			}
		}
	}
	return aside, os.Rename(part, path)
}
