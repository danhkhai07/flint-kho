package backup_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flintsoftware.vn/flint-kho/internal/platform/backup"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/database"
	"flintsoftware.vn/flint-kho/internal/suite"
)

var ctx = context.Background()

const settings = `{"modules":["kho"],"brand":{"name":"Kho A"},"units":["Cái"]}`

type shop struct {
	*testing.T
	folder, path string
	db           *database.DB
	copies       *backup.Service
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func open(t *testing.T) *shop {
	t.Helper()
	s := &shop{T: t, folder: t.TempDir()}
	s.path = filepath.Join(s.folder, "a.sqlite")
	must(t, os.MkdirAll(filepath.Join(s.folder, "khach/public/anh"), 0o755))
	must(t, os.WriteFile(filepath.Join(s.folder, "khach/config.json"), []byte(settings), 0o644))
	must(t, os.WriteFile(filepath.Join(s.folder, "khach/public/anh/logo.svg"), []byte("<svg/>"), 0o644))
	must(t, os.Symlink("/etc/passwd", filepath.Join(s.folder, "khach/public/lien-ket")))
	s.start()
	s.copies = &backup.Service{DB: s.db, Dir: filepath.Join(s.folder, "backups"), Keep: 3, Product: "kho", Client: "Kho A", Version: "1", Folder: filepath.Join(s.folder, "khach")}
	t.Cleanup(func() { s.db.Close() })
	return s
}

func (s *shop) start() {
	s.Helper()
	db, err := database.Open(s.path)
	must(s.T, err)
	s.db = db
	must(s.T, try(ctx, s.path))
	if s.copies != nil {
		s.copies.DB = db
	}
}

func try(ctx context.Context, path string) error {
	cfg, err := config.Parse([]byte(settings))
	if err != nil {
		return err
	}
	db, err := database.Open(path)
	if err != nil {
		return err
	}
	defer db.Close()
	s, err := suite.New(ctx, db, cfg, []byte(settings), nil)
	if err != nil {
		return err
	}
	if strange, err := s.Strange(ctx); err != nil || len(strange) > 0 {
		return errors.Join(err, errors.New("strange: "+strings.Join(strange, ",")))
	}
	return nil
}

func (s *shop) add(name string) {
	s.Helper()
	_, err := s.db.Exec(ctx, "INSERT INTO warehouses(id,code,name) VALUES (?,?,?)", name, name, name)
	must(s.T, err)
}

func (s *shop) names() string {
	s.Helper()
	list, err := database.All[string](ctx, s.db, "SELECT name FROM warehouses ORDER BY name")
	must(s.T, err)
	return strings.Join(list, ",")
}

func (s *shop) make() string {
	s.Helper()
	name, err := s.copies.Make(ctx)
	must(s.T, err)
	return filepath.Join(s.copies.Dir, name)
}

func (s *shop) plan(from string) backup.Plan {
	current := *s.copies
	current.DB = nil
	return backup.Plan{From: from, Path: s.path, Product: "kho", Try: try, Current: &current}
}

// restore stops the shop, puts the copy back and opens it again.
func (s *shop) restore(p backup.Plan) (*backup.Result, error) {
	s.Helper()
	must(s.T, s.db.Close())
	out, err := backup.Restore(ctx, p)
	s.start()
	left, _ := filepath.Glob(filepath.Join(s.folder, ".khoi-phuc-*"))
	if len(left) > 0 {
		s.Fatal("left behind:", left)
	}
	return out, err
}

func (s *shop) unchanged(p backup.Plan, why string) {
	s.Helper()
	before := s.names()
	_, err := s.restore(p)
	if err == nil || !strings.Contains(err.Error(), why) {
		s.Fatalf("want %q, got %v", why, err)
	}
	if s.names() != before {
		s.Fatal("the data changed:", s.names())
	}
}

func TestThereAndBack(t *testing.T) {
	s := open(t)
	s.add("một")
	_, err := s.db.Exec(ctx, "INSERT INTO sessions(digest,expires,user_id) VALUES ('x',9999999999999,'')")
	must(t, err)
	file := s.make()
	if info, _ := os.Stat(file); info.Mode().Perm() != 0o600 {
		t.Fatal(info.Mode())
	}
	m, err := backup.Inspect(file)
	must(t, err)
	if m.Product != "kho" || m.Client != "Kho A" || m.Schema["inventory"] == 0 || len(m.Files) != 3 || m.Files[0].Name != "data.sqlite" {
		t.Fatalf("%+v", m)
	}
	s.add("hai")
	must(t, os.WriteFile(filepath.Join(s.folder, "khach/public/anh/logo.svg"), []byte("mới"), 0o644))

	p := s.plan(file)
	out, err := s.restore(p)
	must(t, err)
	if s.names() != "một" || out.Safety == "" || out.Aside != "" {
		t.Fatal(s.names(), out)
	}
	if in, _ := database.Exists(ctx, s.db, "SELECT 1 FROM sessions"); in {
		t.Fatal("an old sign-in came back")
	}
	if raw, _ := os.ReadFile(filepath.Join(s.folder, "khach/public/anh/logo.svg")); string(raw) != "mới" {
		t.Fatal("the logo was replaced without being asked")
	}

	// The copy from before the restore brings everything back, this time with the logo.
	p = s.plan(filepath.Join(s.copies.Dir, out.Safety))
	p.From, p.Folder = file, filepath.Join(s.folder, "khach")
	out, err = s.restore(p)
	must(t, err)
	if raw, _ := os.ReadFile(filepath.Join(s.folder, "khach/public/anh/logo.svg")); string(raw) != "<svg/>" {
		t.Fatal(string(raw))
	}
	if raw, _ := os.ReadFile(filepath.Join(out.Folder, "public/anh/logo.svg")); string(raw) != "mới" {
		t.Fatal("the logo from before is gone")
	}
}

func TestSafetyCopyBringsBackWhatWasThere(t *testing.T) {
	s := open(t)
	file := s.make()
	s.add("sau")
	out, err := s.restore(s.plan(file))
	must(t, err)
	if s.names() != "" {
		t.Fatal(s.names())
	}
	_, err = s.restore(s.plan(filepath.Join(s.copies.Dir, out.Safety)))
	must(t, err)
	if s.names() != "sau" {
		t.Fatal(s.names())
	}
}

func TestRetention(t *testing.T) {
	s := open(t)
	other := filepath.Join(s.copies.Dir, "ghi-chu.txt")
	for range 6 {
		s.make()
	}
	must(t, os.WriteFile(other, nil, 0o600))
	for range 7 {
		_, err := s.restore(s.plan(s.make()))
		must(t, err)
	}
	list, err := s.copies.List()
	must(t, err)
	kinds := map[bool]int{}
	for _, c := range list {
		kinds[strings.Contains(c.Name, "truoc-khoi-phuc")]++
	}
	if kinds[false] != 3 || kinds[true] != 5 {
		t.Fatal(kinds)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("a file that is not ours was removed")
	}
}

// Every damage is found before anything is touched.
func TestDamagedArchives(t *testing.T) {
	s := open(t)
	s.add("cũ")
	good, err := os.ReadFile(s.make())
	must(t, err)
	s.add("mới")
	bad := filepath.Join(s.folder, "bad.tar.gz")
	put := func(raw []byte) backup.Plan { must(t, os.WriteFile(bad, raw, 0o600)); return s.plan(bad) }

	for _, at := range []int{len(good) / 4, len(good) / 2, len(good) - 20, len(good) - 5} { // one byte
		raw := bytes.Clone(good)
		raw[at] ^= 0xff
		s.unchanged(put(raw), "hỏng")
	}
	s.unchanged(put(good[:len(good)/2]), "hỏng") // half a download
	s.unchanged(put(good[:len(good)-4]), "hỏng")
	s.unchanged(put([]byte("không phải bản sao lưu")), "không phải bản sao lưu")
	s.unchanged(put(nil), "không phải bản sao lưu")

	// Somebody packed it again: gzip is fine, the content is not.
	s.unchanged(put(repack(t, good, func(name string, raw []byte) (string, []byte) {
		if name == "data.sqlite" {
			raw[len(raw)-1] ^= 0xff
		}
		return name, raw
	})), "sai mã kiểm tra")
	s.unchanged(put(repack(t, good, func(name string, raw []byte) (string, []byte) {
		if name == "data.sqlite" {
			return "", nil
		}
		return name, raw
	})), "thiếu data.sqlite")
	s.unchanged(put(repack(t, good, func(name string, raw []byte) (string, []byte) {
		return strings.Replace(name, "client/config.json", "../../thoat.txt", 1), raw
	})), "không khớp")
	change := func(edit func(m map[string]any)) []byte {
		return repack(t, good, func(name string, raw []byte) (string, []byte) {
			if name == "manifest.json" {
				var m map[string]any
				must(t, json.Unmarshal(raw, &m))
				edit(m)
				raw, _ = json.Marshal(m)
			}
			return name, raw
		})
	}
	s.unchanged(put(change(func(m map[string]any) { m["files"].([]any)[1].(map[string]any)["name"] = "client/../../thoat.txt" })), "tên file lạ")
	s.unchanged(put(change(func(m map[string]any) { m["format"] = 2 })), "mới hơn")
	s.unchanged(put(change(func(m map[string]any) { m["product"] = "gara" })), `của module "gara"`)
	if _, err := os.Stat(filepath.Join(filepath.Dir(s.folder), "thoat.txt")); err == nil {
		t.Fatal("a file was written outside")
	}
	out, err := s.restore(put(good))
	must(t, err)
	if s.names() != "cũ" || out.Safety == "" {
		t.Fatal(s.names())
	}
}

func repack(t *testing.T, archive []byte, change func(name string, raw []byte) (string, []byte)) []byte {
	t.Helper()
	zip, err := gzip.NewReader(bytes.NewReader(archive))
	must(t, err)
	in := tar.NewReader(zip)
	var out bytes.Buffer
	packed := gzip.NewWriter(&out)
	box := tar.NewWriter(packed)
	for {
		h, err := in.Next()
		if err == io.EOF {
			break
		}
		must(t, err)
		raw, err := io.ReadAll(in)
		must(t, err)
		if h.Name, raw = change(h.Name, raw); h.Name == "" {
			continue
		}
		h.Size = int64(len(raw))
		must(t, box.WriteHeader(h))
		box.Write(raw)
	}
	must(t, errors.Join(box.Close(), packed.Close()))
	return out.Bytes()
}

// Data that a newer program has written, and data of another module, also as the bare files of the first releases.
func TestNewerAndForeignData(t *testing.T) {
	s := open(t)
	s.add("một")
	for query, why := range map[string]string{
		"UPDATE schema_versions SET version=99 WHERE domain='inventory'": "use a newer release",
		"INSERT INTO schema_versions VALUES ('garage',1)":                "strange: garage",
	} {
		other := open(t)
		_, err := other.db.Exec(ctx, query)
		must(t, err)
		s.unchanged(s.plan(other.make()), why)
		bare := filepath.Join(other.folder, "bare.sqlite")
		_, err = other.db.Exec(ctx, "VACUUM INTO ?", bare)
		must(t, err)
		s.unchanged(s.plan(bare), why)
	}
	old := open(t)
	old.add("bản cũ")
	bare := filepath.Join(old.folder, "flint-2026-12-25-01-02-03.sqlite")
	_, err := old.db.Exec(ctx, "VACUUM INTO ?", bare)
	must(t, err)
	_, err = s.restore(s.plan(bare))
	must(t, err)
	if s.names() != "bản cũ" {
		t.Fatal(s.names())
	}
}

// The power goes at any stage: the shop opens with its old data, and trying again works.
func TestInterruptedRestore(t *testing.T) {
	s := open(t)
	s.add("cũ")
	file := s.make()
	s.add("mới")
	for _, stage := range []string{"checked", "kept"} {
		p := s.plan(file)
		p.StopAt(stage, errors.New("mất điện"))
		s.unchanged(p, "mất điện")
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	must(t, s.db.Close())
	if _, err := backup.Restore(stopped, s.plan(file)); err == nil {
		t.Fatal("went on after being stopped")
	}
	s.start()
	if s.names() != "cũ,mới" {
		t.Fatal(s.names())
	}
	_, err := s.restore(s.plan(file))
	must(t, err)
	if s.names() != "cũ" {
		t.Fatal(s.names())
	}
}

// Changes that are still in the -wal file belong to the copy, and never leak into the restored database.
func TestOpenJournal(t *testing.T) {
	s := open(t)
	file := s.make()
	s.add("trong wal")
	if info, err := os.Stat(s.path + "-wal"); err != nil || info.Size() == 0 {
		t.Fatal("this test needs a -wal file")
	}
	raw := map[string][]byte{}
	for _, end := range []string{"", "-wal"} { // as a crash would leave them
		raw[end], _ = os.ReadFile(s.path + end)
	}
	must(t, s.db.Close())
	for end, text := range raw {
		must(t, os.WriteFile(s.path+end, text, 0o600))
	}
	out, err := backup.Restore(ctx, s.plan(file))
	must(t, err)
	s.start()
	if s.names() != "" {
		t.Fatal("old changes came back:", s.names())
	}
	_, err = s.restore(s.plan(filepath.Join(s.copies.Dir, out.Safety)))
	must(t, err)
	if s.names() != "trong wal" {
		t.Fatal("the safety copy misses the last change:", s.names())
	}
}

// A database that cannot be read any more is what people restore for. It is kept as it is.
func TestBrokenCurrentData(t *testing.T) {
	s := open(t)
	s.add("một")
	file := s.make()
	must(t, s.db.Close())
	must(t, os.WriteFile(s.path, []byte("hỏng rồi"), 0o600))
	must(t, os.WriteFile(s.path+"-wal", []byte("cũng hỏng"), 0o600))
	out, err := backup.Restore(ctx, s.plan(file))
	must(t, err)
	s.start()
	if raw, _ := os.ReadFile(out.Aside); s.names() != "một" || string(raw) != "hỏng rồi" {
		t.Fatal(s.names(), out)
	}
	must(t, s.db.Close())
	for _, end := range []string{"", "-wal", "-shm"} {
		os.Remove(s.path + end)
	}
	if _, err := backup.Restore(ctx, s.plan(file)); err != nil { // onto a new machine
		t.Fatal(err)
	}
	s.start()
}

func TestHook(t *testing.T) {
	s := open(t)
	taken := filepath.Join(s.folder, "nơi khác")
	hook := filepath.Join(s.folder, "hook.sh")
	must(t, os.WriteFile(hook, []byte("#!/bin/sh\ncp \"$1\" \""+taken+"\"\n"), 0o700))
	s.copies.Hook = hook
	file := s.make()
	must(t, s.copies.Deliver(ctx, filepath.Base(file)))
	if _, err := backup.Inspect(taken); err != nil {
		t.Fatal(err)
	}
	must(t, os.WriteFile(hook, []byte("#!/bin/sh\necho hết chỗ >&2; exit 3\n"), 0o700))
	if err := s.copies.Deliver(ctx, filepath.Base(file)); err == nil || !strings.Contains(err.Error(), "hết chỗ") {
		t.Fatal(err)
	}
}
