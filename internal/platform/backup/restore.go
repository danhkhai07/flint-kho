package backup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"flintsoftware.vn/flint-kho/internal/platform/database"
)

// Plan says what to put back and where. The server must not be running.
type Plan struct {
	From    string // an archive, or a bare database of the first releases
	Path    string // the database that is replaced
	Product string
	// Try opens the data with this program, which brings old tables up to date and refuses newer ones.
	Try func(ctx context.Context, path string) error
	// Current makes the copies of what is there now.
	Current *Service
	// Folder gets the configuration and logo of the archive; empty leaves them as they are.
	Folder string

	stop func(stage string) error // for tests: a power cut
}

// Result says where the old data went.
type Result struct {
	Manifest *Manifest // nil for a bare database
	Safety   string    // the archive with the data from before
	Aside    string    // or, when that data could not be read any more, its files as they were
	Folder   string    // the old configuration and logo
}

// Restore checks everything first, keeps the current data and then puts the copy in its place in one step: before that
// step the shop has its old data, after it the new, and there is nothing in between.
func Restore(ctx context.Context, p Plan) (*Result, error) {
	folder := filepath.Dir(p.Path)
	work, err := os.MkdirTemp(folder, ".khoi-phuc-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	out := &Result{}
	fresh := filepath.Join(work, dataFile)
	if out.Manifest, err = p.fetch(work, fresh); err != nil {
		return nil, err
	}
	if err := Check(ctx, fresh); err != nil {
		return nil, err
	}
	if err := p.Try(ctx, fresh); err != nil {
		return nil, err
	}
	if err := forgetSessions(ctx, fresh); err != nil {
		return nil, err
	}
	if err := whole(ctx, fresh); err != nil {
		return nil, err
	}
	if err := p.at("checked"); err != nil {
		return nil, err
	}
	if err := p.keep(ctx, out); err != nil {
		return nil, fmt.Errorf("chưa giữ lại được dữ liệu hiện tại nên chưa thay gì: %w", err)
	}
	if err := p.at("kept"); err != nil {
		return nil, err
	}
	if err := os.Rename(fresh, p.Path); err != nil {
		return out, err
	}
	if err := syncFolder(folder); err != nil {
		return out, err
	}
	if p.Folder != "" && out.Manifest != nil {
		if err := p.client(work, out); err != nil {
			return out, fmt.Errorf("dữ liệu đã khôi phục, nhưng cấu hình và logo thì chưa: %w", err)
		}
	}
	return out, nil
}

func (p *Plan) at(stage string) error {
	if p.stop != nil {
		return p.stop(stage)
	}
	return nil
}

// fetch puts the data of the copy into the working folder.
func (p *Plan) fetch(work, fresh string) (*Manifest, error) {
	in, err := os.Open(p.From)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	start := make([]byte, 16)
	n, _ := io.ReadFull(in, start)
	switch {
	case bytes.HasPrefix(start[:n], []byte{0x1f, 0x8b}):
		m, err := Inspect(p.From) // first without writing anything
		if err != nil {
			return nil, err
		}
		if m.Product != p.Product {
			return nil, fmt.Errorf("bản sao lưu này của module %q, còn đây là module %q", m.Product, p.Product)
		}
		return unpack(p.From, work)
	case string(start[:n]) == "SQLite format 3\x00":
		if _, err := in.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		out, err := os.OpenFile(fresh, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, err
		}
		_, err = io.Copy(out, in)
		return nil, errors.Join(err, out.Sync(), out.Close())
	}
	return nil, errors.New("file này không phải bản sao lưu của Flint")
}

// whole moves everything that is still in the -wal file into the database, so that one file is all there is.
func whole(ctx context.Context, path string) error {
	db, err := database.OpenPlain(path)
	if err != nil {
		return err
	}
	_, err = database.All[string](ctx, db, "PRAGMA journal_mode=DELETE")
	if err = errors.Join(err, db.Close()); err != nil {
		return err
	}
	for _, end := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Stat(path + end); err == nil {
			return fmt.Errorf("%s vẫn đang được dùng", path)
		}
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

// keep makes an archive of the current data. Data that cannot be read any more is moved aside as it is. Afterwards no
// -wal file is left, which SQLite would otherwise play into the restored database.
func (p *Plan) keep(ctx context.Context, out *Result) error {
	if _, err := os.Stat(p.Path); errors.Is(err, os.ErrNotExist) {
		return p.drop()
	} else if err != nil {
		return err
	}
	good := func() error {
		db, err := database.OpenPlain(p.Path)
		if err != nil {
			return err
		}
		s := *p.Current
		s.DB = db
		out.Safety, err = s.make(ctx, safety)
		return errors.Join(err, db.Close())
	}()
	if good == nil {
		if good = whole(ctx, p.Path); good == nil {
			return nil
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	aside := fmt.Sprintf("%s.truoc-khoi-phuc-%d", p.Path, time.Now().UnixMilli())
	for _, end := range []string{"", "-wal", "-shm"} { // copies: the old database stays in place until the last step
		if err := duplicate(p.Path+end, aside+end); err != nil && !errors.Is(err, os.ErrNotExist) {
			return errors.Join(good, err)
		}
	}
	out.Aside = aside
	return p.drop()
}

func (p *Plan) drop() error {
	for _, end := range []string{"-wal", "-shm"} {
		if err := os.Remove(p.Path + end); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func duplicate(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Sync(), out.Close())
}

// client puts config.json and public/ back and keeps the old ones beside them.
func (p *Plan) client(work string, out *Result) error {
	from := filepath.Join(work, filepath.FromSlash(clientFolder))
	old := filepath.Join(p.Folder, fmt.Sprintf("truoc-khoi-phuc-%d", time.Now().UnixMilli()))
	for _, n := range []string{"config.json", "public"} {
		if _, err := os.Stat(filepath.Join(from, n)); errors.Is(err, os.ErrNotExist) {
			continue
		}
		fresh, now := filepath.Join(p.Folder, ".moi-"+n), filepath.Join(p.Folder, n)
		os.RemoveAll(fresh)
		copyIt := duplicate // the two folders may be on different disks, so nothing is renamed across
		if n == "public" {
			copyIt = func(from, to string) error { return os.CopyFS(to, os.DirFS(from)) }
		}
		if err := copyIt(filepath.Join(from, n), fresh); err != nil {
			return err
		}
		if _, err := os.Stat(now); err == nil {
			if err := os.MkdirAll(old, 0o700); err != nil {
				return err
			}
			if err := os.Rename(now, filepath.Join(old, n)); err != nil {
				return err
			}
			out.Folder = old
		}
		if err := os.Rename(fresh, now); err != nil {
			return err
		}
	}
	return nil
}

// syncFolder makes sure that a new name in a folder survives a power cut.
func syncFolder(folder string) error {
	d, err := os.Open(folder)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}
