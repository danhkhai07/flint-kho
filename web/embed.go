// Package web carries the built web app inside the program, so a release is a single file.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var files embed.FS

func Dist() fs.FS { sub, _ := fs.Sub(files, "dist"); return sub }
