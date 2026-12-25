package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

// newClient makes the folder of a new client from the configuration in use, without its data and names.
func newClient(_ context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	flags := flag.NewFlagSet("new", flag.ContinueOnError)
	name, color, menu := flags.String("name", "", ""), flags.String("color", "", ""), flags.String("menu", "", "")
	folder := args[0]
	if err := flags.Parse(args[1:]); err != nil {
		return errors.New(usage)
	}
	switch {
	case *name == "":
		return errors.New("thiếu --name \"Tên cửa hàng\"")
	case *color != "" && !regexp.MustCompile(`^#[0-9a-fA-F]{6}$`).MatchString(*color):
		return errors.New("màu có dạng #0f766e")
	case *menu != "" && !slices.Contains([]string{"side", "top"}, *menu):
		return errors.New("--menu là side (menu trái) hoặc top (menu ngang)")
	}
	target := filepath.Join(folder, "config.json")
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("%s đã có, không ghi đè", target)
	}
	c, err := readClient()
	if err != nil {
		return err
	}
	var file map[string]any
	if err := json.Unmarshal(c.file, &file); err != nil {
		return err
	}
	delete(file, "walkInCustomer")
	brand, _ := file["brand"].(map[string]any)
	if brand == nil {
		brand = map[string]any{}
	}
	brand["name"], brand["tagline"], brand["logo"] = *name, "", ""
	if *color != "" {
		brand["accent"] = *color
	}
	if *menu != "" {
		file["layout"] = *menu
	}
	file["brand"], file["demo"], file["itemFields"] = brand, map[string]any{"enabled": false}, []any{}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := errors.Join(encoder.Encode(file), os.MkdirAll(filepath.Join(folder, "public"), 0o755), os.WriteFile(target, out.Bytes(), 0o644)); err != nil {
		return err
	}
	fmt.Printf("Đã tạo %s. Đặt logo vào %s rồi chạy:\n\n  FLINT_CONFIG=%s flint\n", target, filepath.Join(folder, "public"), target)
	return nil
}
