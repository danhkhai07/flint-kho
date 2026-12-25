// Command demosite finishes a static demo: it puts one client's configuration, sample data and own files
// into the built pages. Usage: demosite [-layout top] [-accent #0a66d8] <folder with config.json> <built pages>
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"flintsoftware.vn/flint-kho/internal/platform/config"
)

func main() {
	layout, accent := flag.String("layout", "", "side or top"), flag.String("accent", "", "another colour than in config.json")
	flag.Parse()
	if flag.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "usage: demosite [-layout top] [-accent #0a66d8] <folder with config.json> <built pages>")
		os.Exit(2)
	}
	if err := build(flag.Arg(0), flag.Arg(1), *layout, *accent); err != nil {
		fmt.Fprintln(os.Stderr, "demosite:", err)
		os.Exit(1)
	}
}

func build(from, to, layout, accent string) error {
	raw, err := os.ReadFile(filepath.Join(from, "config.json"))
	if err != nil {
		return err
	}
	if raw, err = change(raw, layout, accent); err != nil {
		return err
	}
	cfg, err := config.Parse(raw)
	if err != nil {
		return err
	}
	seed, err := os.ReadFile(filepath.Join(from, cfg.Demo.Seed))
	if err != nil {
		return fmt.Errorf("sample data: %w", err)
	}
	if public := filepath.Join(from, "public"); exists(public) {
		err := fs.WalkDir(os.DirFS(public), ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return errors.Join(err, os.MkdirAll(filepath.Join(to, path), 0o755))
			}
			body, err := os.ReadFile(filepath.Join(public, path))
			return errors.Join(err, os.WriteFile(filepath.Join(to, path), body, 0o644))
		})
		if err != nil {
			return err
		}
	}
	page, err := os.ReadFile(filepath.Join(to, "index.html"))
	if err != nil {
		return err
	}
	manifest, err := json.Marshal(cfg.Manifest(""))
	if err != nil {
		return err
	}
	for name, body := range map[string][]byte{"index.html": cfg.BrandPage(page, ""), "manifest.webmanifest": manifest, "demo-config.json": raw, "demo-seed.json": seed,
		// The addresses of the app are pages too, and scripts keep their type.
		"assets/404.html": []byte("404\n"), // or a missing file is answered with the page, and kept for a year
		"_headers":        []byte("/assets/*\n  Cache-Control: public, max-age=31536000, immutable\n/sw.js\n  Cache-Control: no-cache\n")} {
		if err := os.WriteFile(filepath.Join(to, name), body, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// change shows the same client in another way.
func change(raw []byte, layout, accent string) ([]byte, error) {
	var file map[string]any
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, err
	}
	if layout != "" {
		file["layout"] = layout
	}
	if brand, ok := file["brand"].(map[string]any); ok && accent != "" {
		brand["accent"] = accent
	}
	return json.Marshal(file)
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }
