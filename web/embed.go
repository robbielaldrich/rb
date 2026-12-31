// Package web holds the site's pages, built by `npm run build` into dist and
// carried inside the server's binary.
package web

import (
	"embed"
	"io/fs"
)

// dist is embedded with all: so that the .gitkeep in it counts, and the Go
// code still builds in a checkout where the pages haven't been built yet.
//
//go:embed all:dist
var dist embed.FS

// Dist is the built site.
func Dist() (fs.FS, error) { return fs.Sub(dist, "dist") }
