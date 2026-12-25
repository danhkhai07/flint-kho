package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/database"
)

// An archive is a .tar.gz with manifest.json first, then data.sqlite and the client's files under client/. Anybody can
// open one with ordinary tools. The manifest says what must be inside, with the size and SHA-256 of every file.

const (
	format       = 1 // raised when an older program could not read what is written
	manifestFile = "manifest.json"
	dataFile     = "data.sqlite"
	clientFolder = "client/"
	largestFile  = 20 << 20 // of the client's own files; anything bigger is not a logo
)

type Manifest struct {
	Format  int            `json:"format"`
	Product string         `json:"product"`
	Client  string         `json:"client"`
	Version string         `json:"version"`
	MadeAt  string         `json:"made_at"`
	Schema  map[string]int `json:"schema"` // how far the tables of each domain are
	Files   []File         `json:"files"`
}
type File struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

func (s *Service) pack(ctx context.Context, data, target string) error {
	m := Manifest{Format: format, Product: s.Product, Client: s.Client, Version: s.Version, MadeAt: kernel.Now()}
	var err error
	if m.Schema, err = schema(ctx, data); err != nil {
		return err
	}
	from := map[string]string{dataFile: data}
	if s.Folder != "" {
		if err := s.clientFiles(from); err != nil {
			return err
		}
	}
	names := make([]string, 0, len(from))
	for n := range from {
		names = append(names, n)
	}
	slices.SortFunc(names, func(a, b string) int { // the data first
		if a == dataFile || b == dataFile {
			return map[bool]int{true: -1, false: 1}[a == dataFile]
		}
		return strings.Compare(a, b)
	})
	for _, n := range names {
		f, err := measure(from[n])
		if err != nil {
			return err
		}
		f.Name = n
		m.Files = append(m.Files, f)
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	zip, _ := gzip.NewWriterLevel(out, gzip.BestSpeed)
	box := tar.NewWriter(zip)
	head, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := box.WriteHeader(&tar.Header{Name: manifestFile, Mode: 0o600, Size: int64(len(head))}); err != nil {
		return err
	}
	if _, err := box.Write(head); err != nil {
		return err
	}
	for _, f := range m.Files {
		if err := add(box, f, from[f.Name]); err != nil {
			return err
		}
	}
	return errors.Join(box.Close(), zip.Close(), out.Sync(), out.Close())
}

func add(box *tar.Writer, f File, from string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := box.WriteHeader(&tar.Header{Name: f.Name, Mode: 0o600, Size: f.Size}); err != nil {
		return err
	}
	_, err = io.Copy(box, in)
	return err
}

// clientFiles adds config.json and public/. Links are left out: they may point anywhere on the machine.
func (s *Service) clientFiles(from map[string]string) error {
	config := filepath.Join(s.Folder, "config.json")
	if _, err := os.Stat(config); err == nil {
		from[clientFolder+"config.json"] = config
	}
	public := filepath.Join(s.Folder, "public")
	err := filepath.WalkDir(public, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		info, err := d.Info()
		if err != nil || info.Size() > largestFile {
			return err
		}
		rel, err := filepath.Rel(s.Folder, p)
		from[clientFolder+filepath.ToSlash(rel)] = p
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func measure(file string) (File, error) {
	in, err := os.Open(file)
	if err != nil {
		return File{}, err
	}
	defer in.Close()
	sum := sha256.New()
	n, err := io.Copy(sum, in)
	return File{Size: n, SHA256: hex.EncodeToString(sum.Sum(nil))}, err
}

func schema(ctx context.Context, file string) (map[string]int, error) {
	db, err := database.OpenCopy(file)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := database.All[struct {
		Domain  string `json:"domain"`
		Version int    `json:"version"`
	}](ctx, db, "SELECT domain, version FROM schema_versions")
	out := map[string]int{}
	for _, r := range rows {
		out[r.Domain] = r.Version
	}
	return out, err
}

// Inspect reads an archive from the first byte to the last and compares it with its manifest.
func Inspect(file string) (*Manifest, error) { return unpack(file, "") }

func damaged(why string, args ...any) error {
	return fmt.Errorf("bản sao lưu bị hỏng hoặc đã bị sửa: "+why, args...)
}

// unpack writes the files into a folder, or only checks them when there is none. Nothing outside the manifest is written.
func unpack(file, into string) (*Manifest, error) {
	in, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	zip, err := gzip.NewReader(in)
	if err != nil {
		return nil, damaged("%w", err)
	}
	box := tar.NewReader(zip)
	head, err := box.Next()
	if err != nil {
		return nil, damaged("%w", err)
	}
	if head.Name != manifestFile || head.Size > 1<<20 {
		return nil, errors.New("file này không phải bản sao lưu của Flint")
	}
	raw, err := io.ReadAll(box)
	if err != nil {
		return nil, damaged("%w", err)
	}
	m := &Manifest{}
	if err := json.Unmarshal(raw, m); err != nil {
		return nil, damaged("%w", err)
	}
	if m.Format > format {
		return nil, fmt.Errorf("bản sao lưu này do phiên bản mới hơn (%s) tạo ra, hãy nâng cấp phần mềm trước", m.Version)
	}
	expected := map[string]File{}
	for _, f := range m.Files {
		if f.Name != dataFile && !(strings.HasPrefix(f.Name, clientFolder) && filepath.IsLocal(f.Name) && path.Clean(f.Name) == f.Name) {
			return nil, damaged("tên file lạ %q", f.Name)
		}
		expected[f.Name] = f
	}
	if _, ok := expected[dataFile]; !ok || len(expected) != len(m.Files) {
		return nil, damaged("danh sách file không đúng")
	}
	for {
		h, err := box.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, damaged("%w", err)
		}
		f, ok := expected[h.Name]
		if !ok || h.Typeflag != tar.TypeReg || h.Size != f.Size {
			return nil, damaged("%s không khớp danh sách", h.Name)
		}
		delete(expected, h.Name)
		if err := take(box, f, into); err != nil {
			return nil, err
		}
	}
	if _, err := io.Copy(io.Discard, zip); err != nil { // the checksum of the whole stands at the very end
		return nil, damaged("%w", err)
	}
	for missing := range expected {
		return nil, damaged("thiếu %s", missing)
	}
	return m, nil
}

// source tells a damaged archive from a full disk: only what goes wrong while reading is the archive's fault.
type source struct{ io.Reader }

func (s source) Read(p []byte) (int, error) {
	n, err := s.Reader.Read(p)
	if err != nil && err != io.EOF {
		err = damaged("%w", err)
	}
	return n, err
}

func take(in io.Reader, f File, into string) error {
	sum := sha256.New()
	var out io.Writer = sum
	if into != "" {
		target := filepath.Join(into, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		defer file.Close()
		defer file.Sync()
		out = io.MultiWriter(file, sum)
	}
	if _, err := io.Copy(out, source{in}); err != nil {
		return err
	}
	if hex.EncodeToString(sum.Sum(nil)) != f.SHA256 {
		return damaged("%s sai mã kiểm tra", f.Name)
	}
	return nil
}
